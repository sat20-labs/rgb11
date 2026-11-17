package consignment

import (
	"bytes"
	"errors"
	"fmt"
	"math"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/anchors"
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
	ExternalAnchors      []schemas.ExternalAnchor
	WitnessTxIDs         [][32]byte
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

// Validate performs the fail-closed client-side validation required before a
// contract or transfer may affect wallet projection. The resolver supplies
// only Bitcoin facts; all RGB state is derived and checked locally.
func (c *Container) Validate(resolver BitcoinResolver) (Validation, error) {
	return c.validate(resolver, false, false)
}

// ValidateHistory checks operations, their ancestor graph, seal closures and
// freshly resolved Bitcoin witnesses, as in official RGB 0.11.2-rc.1. A historical
// terminal need not remain unspent. This method produces no spendable projection
// and does not mark the container ConsensusValid for wallet import.
func (c *Container) ValidateHistory(resolver BitcoinResolver) error {
	_, err := c.validate(resolver, false, true)
	return err
}

// ValidatePrepared validates a transfer before its embedded Bitcoin witness
// transaction is broadcast. It never accepts a txid-only witness and still
// requires all consumed RGB state outpoints to exist and remain unspent.
func (c *Container) ValidatePrepared(resolver BitcoinResolver) (Validation, error) {
	return c.validate(resolver, true, false)
}

func (c *Container) validate(resolver BitcoinResolver, allowPrepared, historyOnly bool) (Validation, error) {
	return c.validateWithHistoryReport(resolver, allowPrepared, historyOnly, nil)
}

func (c *Container) validateWithHistoryReport(resolver BitcoinResolver, allowPrepared, historyOnly bool,
	collector *historyReportCollector) (Validation, error) {
	return c.validateMode(resolver, allowPrepared, historyOnly, collector, false)
}

func (c *Container) validateMode(resolver BitcoinResolver, allowPrepared, historyOnly bool, collector *historyReportCollector, deterministic bool) (Validation, error) {
	report := Validation{}
	if c != nil {
		c.ConsensusValid = false
	}
	if c == nil || !c.StructuralValid || !c.GenesisValid {
		return report, ErrContainerType
	}
	genesis, _ := c.Value.Field("genesis")
	if !deterministic {
		if err := checkChainNet(c.Value, resolver); err != nil {
			return report, err
		}
	}
	schema, typeSystem := c.SchemaValues()
	genesisCommitment, err := operations.CommitGenesis(genesis)
	if err != nil {
		return report, err
	}
	states := make(map[schemas.InputRef]validatedOutput)
	if err := registerOutputs(states, genesisCommitment.OperationID, genesis, [32]byte{}, CarrierBinding{}); err != nil {
		return report, err
	}
	globals, err := contractGlobals(genesis)
	if err != nil {
		return report, err
	}
	context := schemas.TransitionContext{ContractID: genesisCommitment.OperationID, ContractGlobals: globals}
	consumed := make(map[schemas.InputRef]struct{})
	preparedWitnesses := make(map[[32]byte]*wire.MsgTx)
	graph := map[[32]byte]validatedOp{genesisCommitment.OperationID: {}}
	bundleOps := make(map[[32]byte][][32]byte)
	completeGraph := true

	bundlesValue, ok := c.Value.Field("bundles")
	bundlesValue = bundlesValue.Unwrap()
	if !ok || bundlesValue.Kind != strict_types.ValueList {
		return report, operations.ErrInvalidBundle
	}
	for _, witnessBundle := range bundlesValue.Items {
		witnessBundle = witnessBundle.Unwrap()
		publicWitness, witnessOK := bundleWitness(witnessBundle)
		anchorValue, anchorOK := witnessBundle.Field("anchor")
		bundleValue, bundleOK := witnessBundle.Field("bundle")
		if !witnessOK || !anchorOK || !bundleOK {
			return report, operations.ErrInvalidBundle
		}
		bundle, err := operations.CommitBundle(bundleValue)
		if err != nil {
			return report, err
		}
		mpcProof, dbcProof, err := decodeAnchor(anchorValue)
		if err != nil {
			return report, err
		}
		mpcCommitment, err := anchors.ConvolveMPC(mpcProof, genesisCommitment.OperationID, bundle.BundleID)
		if err != nil {
			return report, fmt.Errorf("%w: %v", ErrBundleAnchor, err)
		}
		var witnessTx *wire.MsgTx
		var witnessTxID [32]byte
		var evidence WitnessEvidence
		if deterministic {
			witnessTx, witnessTxID, evidence, err = resolvePreparedWitness(publicWitness, nil)
		} else if allowPrepared {
			witnessTx, witnessTxID, evidence, err = resolvePreparedWitness(publicWitness, resolver)
		} else {
			witnessTx, witnessTxID, evidence, err = resolveWitness(publicWitness, resolver)
		}
		if err != nil {
			return report, err
		}
		if err := verifyDBC(witnessTx, dbcProof, mpcCommitment); err != nil {
			return report, err
		}
		carrierBinding, err := decodeCarrierBinding(dbcProof, mpcCommitment)
		if err != nil {
			return report, err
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

		inputMap, _ := bundleValue.Field("inputMap")
		verifiedOps := make(map[[32]byte]struct{})
		for _, transition := range bundle.Transitions {
			commitment, err := operations.CommitTransition(transition)
			if err != nil {
				return report, err
			}
			inputs, err := transitionInputs(transition)
			if err != nil {
				return report, err
			}
			for _, input := range inputs {
				if !inputMapCommits(inputMap, input, commitment.OperationID) {
					return report, ErrInputMapMismatch
				}
				if _, ok := consumed[input]; ok {
					return report, ErrDuplicateStateSpend
				}
				previous, ok := states[input]
				if !ok {
					return report, schemas.ErrInputUnresolved
				}
				if !txSpends(witnessTx, previous.outpoint) {
					return report, ErrSealNotClosed
				}
				if evidence.State == WitnessPrepared && !deterministic && !(historyOnly && collector != nil) {
					if err := verifyPreparedInputOutpoint(resolver, previous.outpoint, witnessTxID); err != nil {
						return report, err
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
				return report, err
			}
			report.ExternalAnchors = append(report.ExternalAnchors, validation.ExternalAnchors...)
			if collector != nil {
				collector.recordConsumption(c.ContractID, inputs, states, validation.OperationID,
					bundle.BundleID, witnessTxID, evidence.State)
			}
			for _, input := range inputs {
				consumed[input] = struct{}{}
				delete(states, input)
			}
			if err := registerOutputs(states, validation.OperationID, transition, witnessTxID, carrierBinding); err != nil {
				return report, err
			}
			if err := appendOperationGlobals(context.ContractGlobals, transition); err != nil {
				return report, err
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
		// inputMap may commit additional, undisclosed operations. Such a
		// partial graph cannot establish a unique receiving tip.
		if len(verifiedOps) != len(bundle.InputOperations) {
			completeGraph = false
		}
	}

	if err := validateTerminals(c.Value, consumed); err != nil {
		return report, err
	}
	if deterministic {
		return report, nil
	}
	if err := confirmAnchors(c.Value, report.ExternalAnchors, resolver); err != nil {
		return report, err
	}
	historical, err := historicalSideOpsWithReport(c.Value, graph, bundleOps, completeGraph, collector)
	if err != nil {
		return report, err
	}
	if historyOnly {
		if collector != nil {
			if err := collector.finish(states, preparedWitnesses, completeGraph); err != nil {
				return report, err
			}
		}
		return report, nil
	}
	transfer, _ := c.Value.Field("transfer")
	terminals, hasTerminals := c.Value.Field("terminals")
	terminals = terminals.Unwrap()
	// A static contract preserves its genesis after issuance outputs are spent.
	// Import its validated metadata without reviving those spent allocations.
	genesisOnly := transfer.Unwrap().Name == "false" && len(bundlesValue.Items) == 0 &&
		hasTerminals && terminals.Kind == strict_types.ValueMap && len(terminals.Entries) == 0
	for reference, output := range states {
		var outputValue int64
		var outputScript []byte
		if witnessTx, prepared := preparedWitnesses[output.outpoint.TxID]; prepared {
			if uint64(output.outpoint.Vout) >= uint64(len(witnessTx.TxOut)) {
				return report, ErrOutpointUnknown
			}
			txOut := witnessTx.TxOut[output.outpoint.Vout]
			outputValue = txOut.Value
			outputScript = append([]byte(nil), txOut.PkScript...)
		} else {
			omitSpent := historical[reference.OperationID] ||
				(genesisOnly && reference.OperationID == genesisCommitment.OperationID)
			keep, err := verifyProjectedOutpoint(resolver, output.outpoint, omitSpent)
			if err != nil {
				return report, err
			}
			if !keep {
				continue
			}
		}
		report.CurrentStates = append(report.CurrentStates, ValidatedState{
			Reference: reference, State: output.state, Outpoint: output.outpoint,
			SealDisclosure: append([]byte(nil), output.sealDisclosure...), SealBlinding: output.sealBlinding,
			WitnessTxPtr: output.witnessTxPtr, WitnessTxID: output.witnessTxID,
			CarrierBinding:  cloneCarrierBinding(output.carrierBinding),
			WitnessPrepared: preparedWitnesses[output.outpoint.TxID] != nil,
			OutputValue:     outputValue, OutputScript: outputScript,
		})
	}
	if report.PreparedWitnesses > 0 {
		report.PreparedValid = true
	} else {
		report.ConsensusValid = true
		c.ConsensusValid = true
	}
	return report, nil
}

// historicalSideOps runs only after all disclosed operations and anchors have
// validated. It never changes input validation: only residual state projection
// may omit a known-spent output from a strict ancestor of the receiving bundle.
func historicalSideOps(value strict_types.Value, graph map[[32]byte]validatedOp,
	bundleOps map[[32]byte][][32]byte, complete bool) (map[[32]byte]bool, error) {
	return historicalSideOpsWithReport(value, graph, bundleOps, complete, nil)
}

func historicalSideOpsWithReport(value strict_types.Value, graph map[[32]byte]validatedOp,
	bundleOps map[[32]byte][][32]byte, complete bool, collector *historyReportCollector) (map[[32]byte]bool, error) {
	transfer, _ := value.Field("transfer")
	if transfer.Unwrap().Name != "true" {
		if collector != nil {
			for id := range graph {
				collector.selected[id] = true
			}
		}
		return nil, nil
	}
	terminals, ok := value.Field("terminals")
	terminals = terminals.Unwrap()
	if !ok || terminals.Kind != strict_types.ValueMap {
		return nil, ErrContainerType
	}
	protected := make(map[[32]byte]bool)
	for _, terminal := range terminals.Entries {
		raw, ok := terminal.Key.Bytes()
		if !ok || len(raw) != 32 {
			return nil, operations.ErrInvalidBundle
		}
		var id [32]byte
		copy(id[:], raw)
		if len(bundleOps[id]) == 0 {
			return nil, operations.ErrInvalidBundle
		}
		protected[id] = true
	}
	if len(protected) == 0 {
		if !complete {
			return nil, nil
		}
		parents := make(map[[32]byte]bool)
		for _, node := range graph {
			for _, parent := range node.parents {
				parents[parent] = true
			}
		}
		var tip [32]byte
		count := 0
		for id, node := range graph {
			if !parents[id] {
				tip = node.bundle
				count++
			}
		}
		if count != 1 || len(bundleOps[tip]) == 0 {
			return nil, nil
		}
		protected[tip] = true
	}
	var pending [][32]byte
	for bundle := range protected {
		for _, id := range bundleOps[bundle] {
			if collector != nil {
				collector.selected[id] = true
			}
			pending = append(pending, graph[id].parents...)
		}
	}
	historical := make(map[[32]byte]bool)
	seen := make(map[[32]byte]bool)
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		node, ok := graph[id]
		if !ok {
			// Validated input refs must have a disclosed source operation.
			return nil, schemas.ErrInputUnresolved
		}
		if collector != nil {
			collector.selected[id] = true
		}
		if !protected[node.bundle] {
			historical[id] = true
		}
		pending = append(pending, node.parents...)
	}
	return historical, nil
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
		item = item.Unwrap()
		opValue, opOK := item.Field("op")
		typeValue, typeOK := item.Field("ty")
		indexValue, indexOK := item.Field("no")
		op, bytesOK := opValue.Bytes()
		assignmentType, typeNumberOK := unsignedNumber(typeValue)
		index, indexNumberOK := unsignedNumber(indexValue)
		if !opOK || !typeOK || !indexOK || !bytesOK || len(op) != 32 || !typeNumberOK || !indexNumberOK || index > math.MaxUint16 {
			return nil, operations.ErrInvalidTransition
		}
		var operationID [32]byte
		copy(operationID[:], op)
		inputs = append(inputs, schemas.InputRef{OperationID: operationID, AssignmentType: assignmentType, Index: uint16(index)})
	}
	return inputs, nil
}

func inputMapCommits(value strict_types.Value, input schemas.InputRef, operationID [32]byte) bool {
	value = value.Unwrap()
	for _, entry := range value.Entries {
		key := entry.Key.Unwrap()
		opValue, opOK := key.Field("op")
		typeValue, typeOK := key.Field("ty")
		indexValue, indexOK := key.Field("no")
		op, bytesOK := opValue.Bytes()
		assignmentType, typeNumberOK := unsignedNumber(typeValue)
		index, indexNumberOK := unsignedNumber(indexValue)
		mapped, mappedOK := entry.Value.Bytes()
		if opOK && typeOK && indexOK && bytesOK && typeNumberOK && indexNumberOK && mappedOK &&
			len(op) == 32 && len(mapped) == 32 && bytes.Equal(op, input.OperationID[:]) &&
			assignmentType == input.AssignmentType && index == uint64(input.Index) && bytes.Equal(mapped, operationID[:]) {
			return true
		}
	}
	return false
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

func decodeAnchor(value strict_types.Value) (anchors.MPCProof, strict_types.Value, error) {
	value = value.Unwrap()
	mpcValue, mpcOK := value.Field("mpcProof")
	dbcValue, dbcOK := value.Field("dbcProof")
	posValue, posOK := mpcValue.Unwrap().Field("pos")
	cofactorValue, cofactorOK := mpcValue.Unwrap().Field("cofactor")
	pathValue, pathOK := mpcValue.Unwrap().Field("path")
	pos, posNumberOK := unsignedNumber(posValue)
	cofactor, cofactorNumberOK := unsignedNumber(cofactorValue)
	pathValue = pathValue.Unwrap()
	if !mpcOK || !dbcOK || !posOK || !cofactorOK || !pathOK || !posNumberOK || pos > math.MaxUint32 ||
		!cofactorNumberOK || cofactor > math.MaxUint16 || pathValue.Kind != strict_types.ValueList {
		return anchors.MPCProof{}, strict_types.Value{}, ErrBundleAnchor
	}
	proof := anchors.MPCProof{Position: uint32(pos), Cofactor: uint16(cofactor), Path: make([][32]byte, 0, len(pathValue.Items))}
	for _, item := range pathValue.Items {
		raw, ok := item.Bytes()
		if !ok || len(raw) != 32 {
			return anchors.MPCProof{}, strict_types.Value{}, ErrBundleAnchor
		}
		var hash [32]byte
		copy(hash[:], raw)
		proof.Path = append(proof.Path, hash)
	}
	return proof, dbcValue.Unwrap(), nil
}

func verifyDBC(tx *wire.MsgTx, proof strict_types.Value, commitment [32]byte) error {
	if proof.Kind != strict_types.ValueUnion {
		return ErrBundleAnchor
	}
	carrier := firstCarrier(tx)
	if carrier == nil {
		return ErrBundleAnchor
	}
	switch proof.Name {
	case "opret":
		if err := anchors.VerifyOpretScript(carrier.PkScript, commitment); err != nil {
			return fmt.Errorf("%w: %v", ErrBundleAnchor, err)
		}
	case "tapret":
		if proof.Inner == nil || len(carrier.PkScript) != 34 || carrier.PkScript[0] != 0x51 || carrier.PkScript[1] != 0x20 {
			return ErrBundleAnchor
		}
		internal, nonce, partner, err := decodeTapretProof(proof.Inner.Unwrap())
		if err != nil {
			return err
		}
		outputKey, err := anchors.TapretOutputKeyWithPartner(internal, commitment, nonce, partner)
		if err != nil || !bytes.Equal(carrier.PkScript[2:], outputKey[:]) {
			return ErrBundleAnchor
		}
	default:
		return ErrBundleAnchor
	}
	return nil
}

func decodeCarrierBinding(proof strict_types.Value, commitment [32]byte) (CarrierBinding, error) {
	if proof.Kind != strict_types.ValueUnion {
		return CarrierBinding{}, ErrBundleAnchor
	}
	switch proof.Name {
	case "opret":
		return CarrierBinding{CommitmentMethod: "opret1st"}, nil
	case "tapret":
		if proof.Inner == nil {
			return CarrierBinding{}, ErrBundleAnchor
		}
		internal, nonce, partner, err := decodeTapretProof(proof.Inner.Unwrap())
		if err != nil {
			return CarrierBinding{}, err
		}
		root, err := anchors.TapretMerkleRoot(commitment, nonce, partner)
		if err != nil {
			return CarrierBinding{}, err
		}
		return CarrierBinding{
			CommitmentMethod: "tapret1st", InternalKey: internal, TapretRoot: root,
			TapretProof: append([]byte(nil), proof.Encoded...),
		}, nil
	default:
		return CarrierBinding{}, ErrBundleAnchor
	}
}

func firstCarrier(tx *wire.MsgTx) *wire.TxOut {
	for _, output := range tx.TxOut {
		if (len(output.PkScript) > 0 && output.PkScript[0] == 0x6a) ||
			(len(output.PkScript) == 34 && output.PkScript[0] == 0x51 && output.PkScript[1] == 0x20) {
			return output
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
	for _, input := range tx.TxIn {
		if [32]byte(input.PreviousOutPoint.Hash) == outpoint.TxID && input.PreviousOutPoint.Index == outpoint.Vout {
			return true
		}
	}
	return false
}

// Historical allocations (strict ancestors or static contract genesis) remain
// valid RGB history after their carrier is spent. Require chain evidence to omit
// it; unknown evidence, current inputs and receiving outputs stay fail-closed.
func verifyProjectedOutpoint(resolver BitcoinResolver, outpoint Outpoint, historical bool) (bool, error) {
	if resolver == nil {
		return false, ErrOutpointUnknown
	}
	evidence, err := resolver.ResolveRGB11Outpoint(outpoint)
	if err != nil || !evidence.Known || !evidence.Exists {
		return false, ErrOutpointUnknown
	}
	if evidence.Spent {
		if historical {
			return false, nil
		}
		return false, ErrOutpointSpend
	}
	return true, nil
}

func verifyPreparedInputOutpoint(resolver BitcoinResolver, outpoint Outpoint, witnessTxID [32]byte) error {
	if resolver == nil {
		return ErrOutpointUnknown
	}
	evidence, err := resolver.ResolveRGB11Outpoint(outpoint)
	if err != nil || !evidence.Known || !evidence.Exists {
		return ErrOutpointUnknown
	}
	if !evidence.Spent {
		return nil
	}
	if evidence.SpendingTxID != nil && *evidence.SpendingTxID == witnessTxID {
		return nil
	}
	return ErrOutpointSpend
}
