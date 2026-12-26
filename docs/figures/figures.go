package figures

// All draws every picture, in the guides' order.
func All() []*Fig {
	return []*Fig{
		l1Ordered(),
		l2Race(), l2Instances(),
		l4Shapes(),
		l5Pipeline(),
		l6Oplog(), l6LostAnswer(), l6Rollback(),
		l7StaleRead(), l7Causal(),
		l8Halfway(), l8Conflict(), l8Retry(), l8Commit(),
		l9Targeted(), l9Growing(),
		l10HotShard(), l10Reshard(),
		l11Resume(), l11TwoWrites(),
		l12Gap(),
		l13Moment(), l13Filter(),
		l15View(),
		l16Film(), l16Beside(),
		l18Rolling(),
		l19Stale(),
		l20Split(), l20Votes(),
		l21Pool(),
		l22Modes(),
	}
}
