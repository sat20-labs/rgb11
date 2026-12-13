package consignment

import (
	"errors"
	"math"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/anchors"
	"github.com/sat20-labs/rgb11/consensus/validation"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

var (
	ErrBundleAnchor        = errors.New("RGB11 bundle anchor is invalid")
	ErrSealNotClosed       = errors.New("RGB11 single-use seal is not closed by witness")
	ErrInputMapMismatch    = errors.New("RGB11 bundle input map does not commit transition input")
	ErrDuplicateStateSpend = errors.New("RGB11 state is spent more than once")
)

type ValidatedState struct {
	Reference schemas.InputRef
	State     schemas.ResolvedInput
	Outpoint  Outpoint
	// SealDisclosure is the strict-encoded disclosed seal that locates this
	// state. Wallets persist it as proof material; indexers must not derive it.
	SealDisclosure  []byte
	SealBlinding    uint64
	WitnessTxPtr    bool
	WitnessTxID     [32]byte
	WitnessPrepared bool
	CarrierBinding  CarrierBinding
	OutputValue     int64
	OutputScript    []byte
}

// CarrierBinding is derived from the validated DBC proof for the witness that
// created an allocation. It is consensus evidence, not an Indexer projection.
type CarrierBinding struct {
	CommitmentMethod string
	InternalKey      [32]byte
	TapretRoot       [32]byte
	TapretProof      []byte
}

type Validation struct {
	Bundles              int
	Transitions          int
	Anchors              int
	MinedWitnesses       int
	PendingWitnesses     int
	PreparedWitnesses    int
	PreparedWitnessTxIDs [][32]byte
	CurrentStates        []ValidatedState
	ConsensusValid       bool
	PreparedValid        bool
	Claims               []schemas.LockClaim
	WitnessTxIDs         [][32]byte
	InvalidSpvProofs     []InvalidSpvProof
}

type validatedOp struct {
	bundle  [32]byte
	parents [][32]byte
}

type validatedOutput struct {
	state          schemas.ResolvedInput
	outpoint       Outpoint
	sealDisclosure []byte
	sealBlinding   uint64
	witnessTxPtr   bool
	witnessTxID    [32]byte
	carrierBinding CarrierBinding
}

// validator carries the per-consignment state for the current validation
// pass, corresponding to rgb-consensus::Validator. Resolver and history flags
// preserve the existing SAT20 adapter paths while this package is split.
type validator struct {
	contractID                   *string
	resolver                     BitcoinResolver
	allowPrepared, historyOnly   bool
	collector                    *historyReportCollector
	pending                      *pendingValidation
	chainNet, schema, typeSystem strict_types.Value
	genesisID                    [32]byte
	report                       Validation
	states                       map[schemas.InputRef]validatedOutput
	context                      schemas.TransitionContext
	consumed                     map[schemas.InputRef]struct{}
	preparedWitnesses            map[[32]byte]*wire.MsgTx
	graph                        map[[32]byte]validatedOp
	bundleOps                    map[[32]byte][][32]byte
	completeGraph                bool
	spent                        map[schemas.InputRef]struct{}
}

func (v *validator) nextBundle(witnessBundle strict_types.Value) error {
	deterministic := v.pending != nil
	report := &v.report
	resolver, allowPrepared, historyOnly, collector, pending := v.resolver, v.allowPrepared, v.historyOnly, v.collector, v.pending
	schema, typeSystem, chainNet := v.schema, v.typeSystem, v.chainNet
	states, consumed, preparedWitnesses := v.states, v.consumed, v.preparedWitnesses
	graph, bundleOps, spent := v.graph, v.bundleOps, v.spent
	context := &v.context
	witnessBundle = witnessBundle.Unwrap()
	fields := readWitnessBundle(witnessBundle)
	publicWitness, witnessOK := fields.publicWitness(witnessBundle)
	if !witnessOK || !fields.hasAnchor || !fields.hasBundle {
		return operations.ErrInvalidBundle
	}
	bundle, err := operations.CommitBundle(fields.bundle)
	if err != nil {
		return err
	}
	dbcProof, mpcCommitment, err := anchorCommitment(fields.anchor, v.genesisID, bundle.BundleID)
	if err != nil {
		return err
	}
	var witnessTx *wire.MsgTx
	var witnessTxID [32]byte
	var evidence WitnessEvidence
	if deterministic {
		witnessTx, witnessTxID, evidence, err = resolvePreparedWitness(publicWitness, nil)
	} else {
		var warning *InvalidSpvProof
		witnessTx, witnessTxID, evidence, warning, err = resolveBundleWitness(
			&fields, publicWitness, chainNet, bundle.BundleID, resolver, allowPrepared)
		if warning != nil {
			report.InvalidSpvProofs = append(report.InvalidSpvProofs, *warning)
		}
	}
	if err != nil {
		return err
	}
	carrierBinding, err := validateAnchor(witnessTx, dbcProof, mpcCommitment)
	if err != nil {
		return err
	}
	report.WitnessTxIDs = append(report.WitnessTxIDs, witnessTxID)
	report.Bundles++
	report.Anchors++
	if evidence.State == WitnessMined {
		report.MinedWitnesses++
	} else if evidence.State == WitnessPrepared {
		report.PreparedWitnesses++
		report.PreparedWitnessTxIDs = append(report.PreparedWitnessTxIDs, witnessTxID)
		preparedWitnesses[witnessTxID] = witnessTx
	} else {
		report.PendingWitnesses++
	}

	context.WitnessTxID = witnessTxID
	inputMap, err := bundleInputs(fields.bundle)
	if err != nil {
		return err
	}
	for input := range inputMap {
		spent[input] = struct{}{}
	}
	transitionStart := report.Transitions
	verifiedOps := make(map[[32]byte]struct{})
	for _, transition := range bundle.Transitions {
		validation, inputs, err := validateTransition(schema, typeSystem, transition, *context,
			witnessTx, witnessTxID, inputMap, states, consumed, resolver,
			evidence.State == WitnessPrepared && !deterministic && !(historyOnly && collector != nil))
		if err != nil {
			return err
		}
		report.Claims = append(report.Claims, validation.Claims...)
		if collector != nil {
			collector.recordConsumption(*v.contractID, inputs, states, validation.OperationID,
				bundle.BundleID, witnessTxID, evidence.State)
		}
		for _, input := range inputs {
			consumed[input] = struct{}{}
			delete(states, input)
		}
		if err := registerOutputs(states, validation.OperationID, transition, witnessTxID, carrierBinding); err != nil {
			return err
		}
		if err := appendOperationGlobals(context.ContractGlobals, transition); err != nil {
			return err
		}
		parents := make([][32]byte, 0, len(inputs))
		for _, input := range inputs {
			parents = append(parents, input.OperationID)
		}
		graph[validation.OperationID] = validatedOp{bundle: bundle.BundleID, parents: parents}
		bundleOps[bundle.BundleID] = append(bundleOps[bundle.BundleID], validation.OperationID)
		verifiedOps[validation.OperationID] = struct{}{}
		report.Transitions++
	}
	if pending != nil {
		proof, err := decodeSpvProof(&fields)
		if err != nil {
			return err
		}
		pending.tasks = append(pending.tasks, witnessTask{
			bundleID: bundle.BundleID, txid: witnessTxID, proof: proof, minTime: spvMinTime(chainNet),
			transitions: report.Transitions - transitionStart, claimsEnd: len(report.Claims),
		})
	}
	// inputMap may commit additional, undisclosed operations. Such a
	// partial graph cannot establish a unique receiving tip.
	if len(verifiedOps) != len(bundle.InputOperations) {
		v.completeGraph = false
	}
	return nil
}

// finish confirms the deferred claim set. Current wallet state is handled
// by the consignment adapter after validation, not by the consensus state.
func (v *validator) finish(value strict_types.Value) error {
	if v.pending == nil {
		return confirmClaims(value, v.report.Claims, v.resolver)
	}
	return nil
}

// pendingValidation corresponds to rgb-consensus::PendingValidation for
// supported V1 flows. It contains obligations and does not own a Container
// or SAT20 wallet projection. Ordering is retained for partial reports.
type pendingValidation struct {
	witnesses [][32]byte
	claims    []schemas.LockClaim
	tasks     []witnessTask
	bridge    schemas.BridgeLocation
	bridgeErr error
}

// witnessTask stores the typed evidence request, not a second copy of the
// bundle. This mirrors the role of upstream validation::WitnessTask.
type witnessTask struct {
	bundleID    [32]byte
	txid        [32]byte
	proof       *validation.SpvProof
	minTime     int64
	transitions int
	claimsEnd   int
}

func (t witnessTask) resolve(chain BitcoinResolver) ([32]byte, WitnessEvidence, *InvalidSpvProof, error) {
	witness := func() (*wire.MsgTx, [32]byte, error) { return nil, t.txid, nil }
	fallback := func() (*wire.MsgTx, [32]byte, WitnessEvidence, error) {
		return resolveWitnessTransaction(nil, t.txid, chain, false)
	}
	_, txid, facts, warning, err := resolveWitnessProof(t.proof, t.minTime, t.bundleID, chain, witness, fallback)
	return txid, facts, warning, err
}

func (p *pendingValidation) resolveAll(chain BitcoinResolver) (Validation, error) {
	report := Validation{}
	claimsStart := 0
	for _, task := range p.tasks {
		txid, evidence, warning, err := task.resolve(chain)
		if warning != nil {
			report.InvalidSpvProofs = append(report.InvalidSpvProofs, *warning)
		}
		if err != nil {
			return report, err
		}
		// DBC and seal checks in the first phase read only txid-committed
		// fields. No witness data supplied by the resolver replaces them.
		if txid != task.txid {
			return report, ErrWitnessMismatch
		}
		report.WitnessTxIDs = append(report.WitnessTxIDs, txid)
		report.Bundles++
		report.Anchors++
		if evidence.State == WitnessMined {
			report.MinedWitnesses++
		} else {
			report.PendingWitnesses++
		}
		report.Transitions += task.transitions
		report.Claims = append(report.Claims, p.claims[claimsStart:task.claimsEnd]...)
		claimsStart = task.claimsEnd
	}
	if err := confirmClaimsAtBridge(report.Claims, chain, func() (schemas.BridgeLocation, error) {
		return p.bridge, p.bridgeErr
	}); err != nil {
		return report, err
	}
	return report, nil
}

// validateTransition matches the per-transition work in the upstream
// validator. It does not revalidate the bundle commitment.
func validateTransition(schema, typeSystem, transition strict_types.Value, context schemas.TransitionContext,
	witnessTx *wire.MsgTx, witnessTxID [32]byte, inputMap map[schemas.InputRef][32]byte,
	states map[schemas.InputRef]validatedOutput, consumed map[schemas.InputRef]struct{},
	resolver BitcoinResolver, checkPreparedInputs bool,
) (schemas.TransitionValidation, []schemas.InputRef, error) {
	commitment, err := operations.CommitTransition(transition)
	if err != nil {
		return schemas.TransitionValidation{}, nil, err
	}
	inputs, err := transitionInputs(transition)
	if err != nil {
		return schemas.TransitionValidation{}, nil, err
	}
	for _, input := range inputs {
		if consumer, ok := inputMap[input]; !ok || consumer != commitment.OperationID {
			return schemas.TransitionValidation{}, nil, ErrInputMapMismatch
		}
		if _, ok := consumed[input]; ok {
			return schemas.TransitionValidation{}, nil, ErrDuplicateStateSpend
		}
		previous, ok := states[input]
		if !ok {
			return schemas.TransitionValidation{}, nil, schemas.ErrInputUnresolved
		}
		if !txSpends(witnessTx, previous.outpoint) {
			return schemas.TransitionValidation{}, nil, ErrSealNotClosed
		}
		if checkPreparedInputs {
			if err := verifyPreparedInputOutpoint(resolver, previous.outpoint, witnessTxID); err != nil {
				return schemas.TransitionValidation{}, nil, err
			}
		}
	}
	validation, err := schemas.ValidateTransition(schema, typeSystem, transition, context,
		schemas.InputResolverFunc(func(ref schemas.InputRef) (schemas.ResolvedInput, error) {
			output, ok := states[ref]
			if !ok {
				return schemas.ResolvedInput{}, schemas.ErrInputUnresolved
			}
			return output.state, nil
		}))
	if err != nil {
		return schemas.TransitionValidation{}, nil, err
	}
	return validation, inputs, nil
}

func registerOutputs(states map[schemas.InputRef]validatedOutput, operationID [32]byte, operation strict_types.Value,
	witnessTxID [32]byte, carrierBinding CarrierBinding) error {
	outputs, err := schemas.RevealedOutputs(operation)
	if err != nil {
		return err
	}
	for _, output := range outputs {
		outpoint, blinding, witnessTxPtr, err := assignmentOutpoint(output.Seal, witnessTxID)
		if err != nil {
			return err
		}
		disclosure, err := canonicalSealDisclosure(outpoint, blinding, witnessTxPtr)
		if err != nil {
			return err
		}
		ref := schemas.InputRef{OperationID: operationID, AssignmentType: output.AssignmentType, Index: output.Index}
		states[ref] = validatedOutput{
			state: output.State, outpoint: outpoint,
			sealDisclosure: disclosure,
			sealBlinding:   blinding, witnessTxPtr: witnessTxPtr, witnessTxID: witnessTxID,
			carrierBinding: cloneCarrierBinding(carrierBinding),
		}
	}
	return nil
}

func canonicalSealDisclosure(outpoint Outpoint, blinding uint64, witnessTxPtr bool) ([]byte, error) {
	if witnessTxPtr {
		return seals.NewWitnessBlindSeal(outpoint.Vout, blinding).StrictBytes()
	}
	seal, err := seals.NewGraphBlindSeal(outpoint.TxID[:], outpoint.Vout, blinding)
	if err != nil {
		return nil, err
	}
	return seal.StrictBytes()
}

func cloneCarrierBinding(binding CarrierBinding) CarrierBinding {
	binding.TapretProof = append([]byte(nil), binding.TapretProof...)
	return binding
}

func assignmentOutpoint(value strict_types.Value, witnessTxID [32]byte) (Outpoint, uint64, bool, error) {
	value = value.Unwrap()
	txidValue, txidOK := value.Field("txid")
	voutValue, voutOK := value.Field("vout")
	blindingValue, blindingOK := value.Field("blinding")
	vout, voutNumberOK := unsignedNumber(voutValue)
	blinding, blindingNumberOK := unsignedNumber(blindingValue)
	if !txidOK || !voutOK || !blindingOK || !voutNumberOK || vout > math.MaxUint32 || !blindingNumberOK {
		return Outpoint{}, 0, false, ErrSealNotClosed
	}
	var txid [32]byte
	witnessTxPtr := false
	if raw, ok := txidValue.Bytes(); ok {
		if len(raw) != 32 {
			return Outpoint{}, 0, false, ErrSealNotClosed
		}
		copy(txid[:], raw)
	} else {
		pointer := txidValue.Unwrap()
		if pointer.Kind != strict_types.ValueUnion {
			return Outpoint{}, 0, false, ErrSealNotClosed
		}
		switch pointer.Name {
		case "witnessTx":
			if witnessTxID == ([32]byte{}) {
				return Outpoint{}, 0, false, ErrSealNotClosed
			}
			txid = witnessTxID
			witnessTxPtr = true
		case "txid":
			if pointer.Inner == nil {
				return Outpoint{}, 0, false, ErrSealNotClosed
			}
			raw, ok := pointer.Inner.Bytes()
			if !ok || len(raw) != 32 {
				return Outpoint{}, 0, false, ErrSealNotClosed
			}
			copy(txid[:], raw)
		default:
			return Outpoint{}, 0, false, ErrSealNotClosed
		}
	}
	return Outpoint{TxID: txid, Vout: uint32(vout)}, blinding, witnessTxPtr, nil
}

func transitionInputs(transition strict_types.Value) ([]schemas.InputRef, error) {
	value, ok := transition.Field("inputs")
	value = value.Unwrap()
	if !ok || (value.Kind != strict_types.ValueList && value.Kind != strict_types.ValueSet) {
		return nil, operations.ErrInvalidTransition
	}
	inputs := make([]schemas.InputRef, 0, len(value.Items))
	for _, item := range value.Items {
		input, err := decodeInputRef(item)
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, input)
	}
	return inputs, nil
}

func decodeInputRef(value strict_types.Value) (schemas.InputRef, error) {
	value = value.Unwrap()
	opValue, opOK := value.Field("op")
	typeValue, typeOK := value.Field("ty")
	indexValue, indexOK := value.Field("no")
	op, bytesOK := opValue.Bytes()
	assignmentType, typeNumberOK := unsignedNumber(typeValue)
	index, indexNumberOK := unsignedNumber(indexValue)
	if !opOK || !typeOK || !indexOK || !bytesOK || len(op) != 32 || !typeNumberOK || !indexNumberOK || index > math.MaxUint16 {
		return schemas.InputRef{}, operations.ErrInvalidTransition
	}
	return schemas.InputRef{OperationID: [32]byte(op), AssignmentType: assignmentType, Index: uint16(index)}, nil
}

func contractGlobals(genesis strict_types.Value) (map[uint64][][]byte, error) {
	value, ok := genesis.Field("globals")
	value = value.Unwrap()
	if !ok || value.Kind != strict_types.ValueMap {
		return nil, operations.ErrInvalidGenesis
	}
	result := make(map[uint64][][]byte)
	for _, entry := range value.Entries {
		id, ok := unsignedNumber(entry.Key)
		states := entry.Value.Unwrap()
		if !ok || states.Kind != strict_types.ValueList {
			return nil, operations.ErrInvalidGenesis
		}
		for _, state := range states.Items {
			raw, ok := state.Bytes()
			if !ok {
				return nil, operations.ErrInvalidGenesis
			}
			result[id] = append(result[id], raw)
		}
	}
	return result, nil
}

// appendOperationGlobals advances the contract-wide global-state view after a
// validated transition. This keeps later transitions on the same history from
// evaluating against genesis-only context.
func appendOperationGlobals(target map[uint64][][]byte, operation strict_types.Value) error {
	updates, err := contractGlobals(operation)
	if err != nil {
		return err
	}
	for typeID, values := range updates {
		for _, value := range values {
			target[typeID] = append(target[typeID], append([]byte(nil), value...))
		}
	}
	return nil
}

func decodeTapretProof(value strict_types.Value) ([32]byte, uint8, *anchors.TapretPartner, error) {
	pathValue, pathOK := value.Field("pathProof")
	internalValue, internalOK := value.Field("internalPk")
	internalRaw, internalBytesOK := internalValue.Bytes()
	partnerValue, partnerOK := pathValue.Unwrap().Field("partnerNode")
	nonceValue, nonceOK := pathValue.Unwrap().Field("nonce")
	nonce, nonceNumberOK := unsignedNumber(nonceValue)
	if !pathOK || !internalOK || !internalBytesOK || len(internalRaw) != 32 || !partnerOK || !nonceOK || !nonceNumberOK || nonce > math.MaxUint8 {
		return [32]byte{}, 0, nil, ErrBundleAnchor
	}
	var internal [32]byte
	copy(internal[:], internalRaw)
	partnerValue = partnerValue.Unwrap()
	if partnerValue.Kind != strict_types.ValueUnion {
		return [32]byte{}, 0, nil, ErrBundleAnchor
	}
	if partnerValue.Name == "none" {
		return internal, uint8(nonce), nil, nil
	}
	if partnerValue.Name != "some" || partnerValue.Inner == nil {
		return [32]byte{}, 0, nil, ErrBundleAnchor
	}
	partnerUnion := partnerValue.Inner.Unwrap()
	if partnerUnion.Kind != strict_types.ValueUnion || partnerUnion.Inner == nil {
		return [32]byte{}, 0, nil, ErrBundleAnchor
	}
	partner := new(anchors.TapretPartner)
	switch partnerUnion.Name {
	case "leftNode":
		raw, ok := partnerUnion.Inner.Bytes()
		if !ok || len(raw) != 32 {
			return [32]byte{}, 0, nil, ErrBundleAnchor
		}
		partner.Kind = anchors.TapretLeftNode
		copy(partner.NodeHash[:], raw)
	case "rightLeaf":
		leaf := partnerUnion.Inner.Unwrap()
		versionValue, versionOK := leaf.Field("version")
		scriptValue, scriptOK := leaf.Field("script")
		version, versionNumberOK := unsignedNumber(versionValue)
		script, scriptBytesOK := scriptValue.Bytes()
		if !versionOK || !scriptOK || !versionNumberOK || version > math.MaxUint8 || !scriptBytesOK {
			return [32]byte{}, 0, nil, ErrBundleAnchor
		}
		partner.Kind, partner.LeafVersion, partner.LeafScript = anchors.TapretRightLeaf, uint8(version), script
	case "rightBranch":
		branch := partnerUnion.Inner.Unwrap()
		leftValue, leftOK := branch.Field("leftNodeHash")
		rightValue, rightOK := branch.Field("rightNodeHash")
		left, leftBytesOK := leftValue.Bytes()
		right, rightBytesOK := rightValue.Bytes()
		if !leftOK || !rightOK || !leftBytesOK || !rightBytesOK || len(left) != 32 || len(right) != 32 {
			return [32]byte{}, 0, nil, ErrBundleAnchor
		}
		partner.Kind = anchors.TapretRightBranch
		copy(partner.LeftNodeHash[:], left)
		copy(partner.RightNodeHash[:], right)
	default:
		return [32]byte{}, 0, nil, ErrBundleAnchor
	}
	return internal, uint8(nonce), partner, nil
}

func txSpends(tx *wire.MsgTx, outpoint Outpoint) bool {
	// A coinbase input can name the null outpoint, but it is not a UTXO.
	if outpoint.Vout == wire.MaxPrevOutIndex && outpoint.TxID == ([32]byte{}) {
		return false
	}
	for _, input := range tx.TxIn {
		if [32]byte(input.PreviousOutPoint.Hash) == outpoint.TxID && input.PreviousOutPoint.Index == outpoint.Vout {
			return true
		}
	}
	return false
}
