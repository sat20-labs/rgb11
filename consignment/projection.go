package consignment

import (
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/schemas"
)

// This file is the SAT20 state projection adapter, not an upstream validator.
// currentStateProjection belongs to the SAT20 adapter. Consensus confirms
// witness and claim evidence without querying the current wallet outputs.
type currentStateProjection struct {
	states      map[schemas.InputRef]validatedOutput
	historical  map[[32]byte]bool
	genesisID   [32]byte
	genesisOnly bool
}

func (p currentStateProjection) project(report Validation, resolver BitcoinResolver) (Validation, error) {
	return projectCurrentStates(report, p.states, p.historical, p.genesisOnly, p.genesisID, nil, resolver)
}

func projectCurrentStates(report Validation, states map[schemas.InputRef]validatedOutput,
	historical map[[32]byte]bool, genesisOnly bool, genesisID [32]byte,
	preparedWitnesses map[[32]byte]*wire.MsgTx, resolver BitcoinResolver,
) (Validation, error) {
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
				(genesisOnly && reference.OperationID == genesisID)
			keep, err := verifyProjectedOutpoint(resolver, output.outpoint, omitSpent)
			if err != nil {
				return report, err
			}
			if !keep {
				continue
			}
		}
		state := output.state
		state.Data = append([]byte(nil), state.Data...)
		report.CurrentStates = append(report.CurrentStates, ValidatedState{
			Reference: reference, State: state, Outpoint: output.outpoint,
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
	}
	return report, nil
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

// finishProjection applies the same SAT20 selection and ready-state rules
// to the outputs already checked by the consensus validator.
func (c *Container) finishProjection(v *validator, pending *PendingValidation, bundleCount int) (Validation, error) {
	report, resolver := v.report, v.resolver
	collector, historyOnly, completeGraph := v.collector, v.historyOnly, v.completeGraph
	states, preparedWitnesses := v.states, v.preparedWitnesses
	historical, err := historicalSideOps(c.Value, v.graph, v.bundleOps, v.spent, v.completeGraph, collector)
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
	// A static contract preserves its genesis after issuance outputs are spent.
	// Import its validated metadata without reviving those spent allocations.
	genesisOnly := readConsignment(c.Value).transfer.Unwrap().Name == "false" && bundleCount == 0
	if pending != nil {
		pending.consignment.projection = currentStateProjection{
			states: states, historical: historical, genesisOnly: genesisOnly, genesisID: v.genesisID,
		}
		return report, nil
	}
	report, err = projectCurrentStates(report, states, historical, genesisOnly,
		v.genesisID, preparedWitnesses, resolver)
	if report.ConsensusValid {
		c.ConsensusValid = true
	}
	return report, err
}
