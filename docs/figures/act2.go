package figures

func l6Oplog() *Fig {
	return New("l6-oplog", "The primary records every write in its oplog, and the secondaries copy the entries in the same order, each at its own pace",
		"c=clients", "p=primary", "s1=secondary 1", "s2=secondary 2").
		Step(1, "c", 3, Blue, ">write 1, 2, 3").Arrow("c", 3, "p", 8, Blue).
		Step(2, "p", 10, Blue, "").Log("p", 13, Cell{"1", Blue}, Cell{"2", Blue}, Cell{"3", Blue}).Note("p", 36, ">oplog").
		Arrow("p", 20, "s1", 28, Green).Step(3, "s1", 30, Green, "").Log("s1", 33, Cell{"1", Green}, Cell{"2", Green}, Cell{"3", Green}).
		Arrow("p", 54, "s2", 61, Orange).Step(4, "s2", 62, Red, "").Log("s2", 65, Cell{"1", Green}, Cell{"2", Green}).Note("s2", 80, "3 is missing")
}

func l6LostAnswer() *Fig {
	return New("l6-lost-answer", "The payment is stored, the answer gets lost, and the game server can only send the same payment again",
		"g=game server", "s=your service", "m=MongoDB").
		Step(1, "g", 3, Blue, ">pays: pay-7").Arrow("g", 3, "s", 9, Blue).
		Step(2, "s", 11, Blue, "").Arrow("s", 13, "m", 20, Blue).Step(3, "m", 22, Green, "_stored").Arrow("m", 24, "s", 31, Green).
		Step(4, "s", 33, Red, "_>the ok gets lost").Lost("s", 35, "g", 44).
		Step(5, "g", 60, Orange, ">no answer: pay-7 again").Arrow("g", 60, "s", 68, Orange).
		Step(6, "s", 70, Orange, "").Arrow("s", 72, "m", 80, Orange).Step(7, "m", 82, Orange, "_stored a second time?")
}

func l6Rollback() *Fig {
	return New("l6-rollback", "A primary that went on alone loses its last writes when the others elect a new primary without them",
		"a=member A", "b=member B", "c=member C").
		Bar("a", 0, 14, Green, "1 2 3").Bar("a", 18, 36, Orange, "4 5 6 alone").
		Bar("b", 0, 12, Green, "1 2 3").Step(1, "b", 16, Red, "").Bar("c", 0, 12, Green, "1 2 3").Crash("c", 16, "").
		Step(2, "a", 40, Red, ">crash").Bar("b", 46, 54, Gray, "").Bar("c", 46, 54, Gray, "").Note("b", 50, "back").Note("c", 50, "back").
		Step(3, "b", 58, Green, ">new primary").Bar("b", 62, 100, Green, "7 8").Bar("c", 62, 100, Green, "7 8").
		Step(4, "a", 78, Red, ">4 5 6 are removed")
}

func l7StaleRead() *Fig {
	return New("l7-stale-read", "A write is confirmed by two of three members, and the next read goes to the third, which has not applied it yet",
		"u=player", "p=primary", "m1=member 1", "m2=member 2").
		Step(1, "u", 3, Blue, ">earns 50").Arrow("u", 3, "p", 8, Blue).Bar("p", 9, 100, Green, "150").
		Arrow("p", 20, "m1", 25, Green).Bar("m1", 0, 25, Gray, "100").Bar("m1", 26, 100, Green, "150").
		Step(2, "u", 36, Green, "confirmed: two have it").
		Bar("m2", 0, 88, Red, "100, locked by a backup").Bar("m2", 89, 100, Green, "150").
		Step(3, "u", 66, Blue, ">balance?").
		Step(4, "u", 88, Red, "100")
}

func l7Causal() *Fig {
	return New("l7-causal", "A read without a time is answered at once with old data; a read that carries the time of the last write waits until the member has applied it",
		"# Without a time", "u=player", "m=member 2",
		"# With the time of the last write", "u2=player", "m2=member 2").
		Step(1, "u", 3, Blue, ">balance?").Arrow("u", 3, "m", 9, Blue).Bar("m", 10, 60, Red, "still at 100").Arrow("m", 16, "u", 24, Red).
		Step(2, "u", 26, Red, ">100, but the player has 150").
		Step(3, "u2", 3, Blue, ">balance, after #4?").Arrow("u2", 3, "m2", 9, Blue).
		Bar("m2", 10, 58, Gray, "waits").Step(4, "m2", 62, Green, "_applies #4").
		Arrow("m2", 64, "u2", 74, Green).Step(5, "u2", 76, Green, ">150")
}

func l8Halfway() *Fig {
	return New("l8-halfway", "A crash between two single writes loses the gems on their way; in a transaction neither write counts without the other",
		"# Two writes", "p=payer", "r=receiver",
		"# One transaction", "p2=payer", "r2=receiver").
		Bar("p", 0, 16, Blue, "1000").Step(1, "p", 20, Blue, "").Bar("p", 24, 100, Blue, "960").
		Bar("r", 0, 48, Orange, "1000").Step(2, "r", 53, Red, ">crash: 40 gems are gone").Bar("r", 58, 100, Orange, "1000").
		Bar("p2", 0, 16, Blue, "1000").Step(3, "p2", 20, Blue, "").Bar("p2", 24, 48, Gray, "960, not visible").
		Bar("r2", 0, 48, Orange, "1000").Step(4, "r2", 53, Green, ">crash: both are undone").
		Bar("p2", 58, 100, Blue, "1000").Bar("r2", 58, 100, Orange, "1000")
}

func l8Conflict() *Fig {
	return New("l8-conflict", "Two transactions write the same wallet: the second gets a WriteConflict and has to start again from the beginning",
		"a=trade A", "w=wallet p1", "b=trade B").
		Bar("w", 0, 14, Green, "1000").
		Step(1, "a", 10, Blue, ">takes 40").Arrow("a", 12, "w", 16, Blue).Bar("w", 17, 54, Blue, "held by A").
		Step(2, "b", 30, Red, "_>takes 25: WriteConflict").Lost("b", 30, "w", 36).
		Step(3, "a", 50, Green, ">commits").Arrow("a", 52, "w", 56, Green).Bar("w", 57, 80, Green, "960").
		Step(4, "b", 74, Orange, "_>reads again, takes 25").Arrow("b", 76, "w", 82, Orange).Bar("w", 83, 100, Green, "935")
}

func l8Retry() *Fig {
	return New("l8-retry", "withTransaction runs the callback again after a conflict; the database undoes the failed run, but not what the callback did elsewhere",
		"c=callback", "d=database", "e=outside|mail, memory").
		Step(1, "c", 3, Blue, ">run 1").Bar("c", 6, 34, Blue, "read, write").Arrow("c", 20, "d", 25, Blue).
		Step(2, "d", 26, Gray, "_conflict: undone").
		Arrow("c", 32, "e", 48, Red).Step(3, "e", 50, Red, "_stays done").
		Step(4, "c", 58, Green, ">run 2").Bar("c", 61, 90, Blue, "read, write").Arrow("c", 80, "d", 86, Green).Step(5, "d", 88, Green, "_committed")
}

func l8Commit() *Fig {
	return New("l8-commit", "The connection breaks during the commit: sending the commit again is safe, running the transaction again is not the same",
		"y=your program", "p=primary").
		Step(1, "y", 3, Blue, ">commit").Arrow("y", 3, "p", 10, Blue).Step(2, "p", 12, Green, "_committed").
		Lost("p", 14, "y", 26).Step(3, "y", 34, Red, ">no answer: committed, or not?").
		Step(4, "y", 76, Green, ">the commit again").Arrow("y", 76, "p", 84, Green).Step(5, "p", 86, Green, "_done already: ok")
}
