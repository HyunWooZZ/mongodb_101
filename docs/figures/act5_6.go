package figures

func l15View() *Fig {
	return NewMap("l15-view", "Support may read a view that shows two fields; the collection behind it, with all fields, stays closed",
		"s=user support", "v=view|players_support", "p=collection|players").
		Step(1, "s", 3, Blue, "").Arrow("s", 3, "v", 20, Green).Bar("v", 22, 46, Green, "name, level").
		Arrow("p", 34, "v", 34, Green).Step(2, "p", 18, Gray, "").Bar("p", 22, 80, Orange, "name, level, email, passwordHash").
		Lost("s", 60, "p", 72).Step(3, "s", 60, Red, "=no role: refused")
}

func l16Film() *Fig {
	return New("l16-film", "The dump is from the night; the oplog has every write since, including the mistake, so a restore has to stop just before it",
		"o=oplog", "n=only the dump", "a=all of the oplog", "w=wanted").
		Step(1, "o", 3, Gray, ">03:00 dump").Log("o", 7, Cell{"buy", Blue}, Cell{"refund", Blue}, Cell{"buy", Blue}, Cell{"fix", Blue}, Cell{"buy", Blue}).
		Step(2, "o", 48, Red, "17:42").Log("o", 51, Cell{"all to 0", Red}, Cell{"drop", Red}).Log("o", 76, Cell{"buy", Blue}, Cell{"buy", Blue}).
		Step(3, "n", 3, Red, ">a whole day is missing").
		Bar("a", 7, 66, Red, "repeats the mistake").Step(4, "a", 70, Red, "").
		Step(5, "w", 3, Green, "").Bar("w", 7, 45, Green, "dump, then up to here").Bar("w", 76, 90, Green, "and these")
}

func l16Beside() *Fig {
	return NewMap("l16-beside", "Restoring over the running database puts old data everywhere; on a second server you can look first and copy back only what is damaged",
		"# Over the running database", "d=dump", "r=running|database",
		"# Beside it", "e=dump, oplog", "s=second|mongod", "t=running|database").
		Bar("d", 7, 22, Gray, "03:00").Arrow("d", 14, "r", 14, Red).
		Step(1, "r", 3, Red, "").Bar("r", 7, 60, Red, "everything is as it was at 03:00").
		Bar("e", 7, 22, Gray, "both").Arrow("e", 14, "s", 14, Blue).
		Step(2, "s", 3, Blue, "").Bar("s", 7, 34, Orange, "restored here").Step(3, "s", 39, Green, "=looks right?").Arrow("s", 28, "t", 28, Green).
		Step(4, "t", 3, Green, "").Bar("t", 20, 48, Green, "what was damaged").Bar("t", 49, 90, Blue, "all else stays as it is")
}

func l18Rolling() *Fig {
	return New("l18-rolling", "If the second machine stops while the first is still copying what it missed, only one machine has all the data",
		"# Too early", "a0=machine 0", "a1=machine 1", "a2=machine 2",
		"# After it has caught up", "b0=machine 0", "b1=machine 1", "b2=machine 2").
		Bar("a0", 0, 100, Green, "all data").
		Bar("a1", 0, 14, Green, "").Step(1, "a1", 18, Gray, "").Bar("a1", 22, 34, Gray, "off").Bar("a1", 35, 62, Orange, "up, but copying").Bar("a1", 63, 100, Green, "all data").
		Bar("a2", 0, 38, Green, "all data").Step(2, "a2", 42, Red, "").Bar("a2", 46, 62, Red, "off").Bar("a2", 63, 80, Orange, "copying").Bar("a2", 81, 100, Green, "all data").
		Bar("b0", 0, 100, Green, "all data").
		Bar("b1", 0, 14, Green, "").Step(3, "b1", 18, Gray, "").Bar("b1", 22, 34, Gray, "off").Bar("b1", 35, 48, Orange, "copying").Bar("b1", 49, 100, Green, "all data").
		Bar("b2", 0, 52, Green, "all data").Step(4, "b2", 56, Green, "").Bar("b2", 60, 72, Gray, "off").Bar("b2", 73, 86, Orange, "copying").Bar("b2", 87, 100, Green, "")
}

func l19Stale() *Fig {
	return New("l19-stale", "A member that was away longer than the oplog reaches needs entries that nobody has any more",
		"# Back in time", "p=machine 0|its oplog", "m=machine 2",
		"# Back too late", "p2=machine 0|its oplog", "m2=machine 2").
		Bar("p", 30, 100, Blue, "entries it still has").
		Bar("m", 0, 40, Green, "has everything to here").Step(1, "m", 44, Green, "").Flow("m", 47, 98, Green, "finds the next entry and goes on").
		Bar("p2", 64, 100, Blue, "entries it still has").Note("p2", 32, "forgotten").
		Bar("m2", 0, 32, Green, "has all to here").Step(2, "m2", 36, Red, "").Bar("m2", 39, 63, Red, "nobody has this").Step(3, "m2", 67, Red, ">stays in RECOVERING")
}

func l20Split() *Fig {
	return NewMap("l20-split", "One member alone sees the same thing when the others are dead and when only the line is cut, so it must not become primary",
		"# The others are dead", "a=data center 1", "b=data center 2",
		"# Only the line is cut", "a2=data center 1", "b2=data center 2").
		Bar("a", 0, 18, Red, "machine 0").Bar("a", 19, 37, Red, "machine 1").Note("a", 42, "=off").
		Bar("b", 0, 18, Blue, "machine 2").Step(1, "b", 24, Red, "=sees 1 of 3: only reads").
		Bar("a2", 0, 18, Green, "machine 0").Bar("a2", 19, 37, Green, "machine 1").Step(2, "a2", 43, Green, "=2 of 3: takes payments right now").
		Bar("b2", 0, 18, Blue, "machine 2").Step(3, "b2", 24, Green, "=sees 1 of 3: only reads")
}

func l20Votes() *Fig {
	return New("l20-votes", "Empty members with a vote raise the majority before they can confirm anything; members that vote only after they have caught up do not",
		"# Forced in, with a vote at once", "a=machine 2", "n=machines 3, 4",
		"# Added when machine 2 is primary", "a2=machine 2", "n2=machines 3, 4").
		Bar("a", 0, 100, Green, "has the payments").
		Step(1, "n", 3, Red, "").Bar("n", 7, 66, Red, "2 votes, no data: nothing can be confirmed").Bar("n", 67, 100, Green, "caught up").
		Bar("a2", 0, 100, Green, "has the payments, and confirms them").
		Step(2, "n2", 3, Green, "").Bar("n2", 7, 66, Gray, "no vote yet, copies").Step(3, "n2", 70, Green, "").Bar("n2", 74, 100, Green, "votes")
}

func l21Pool() *Fig {
	return New("l21-pool", "A pool lends its connections to one request after the other; a request that finds none free waits in the program",
		"r1=request 1", "r2=request 2", "r3=request 3", "s=mongod").
		Step(1, "r1", 3, Blue, "").Bar("r1", 7, 44, Blue, "connection 1").
		Step(2, "r2", 3, Orange, "").Bar("r2", 7, 60, Orange, "connection 2").
		Step(3, "r3", 3, Red, "").Bar("r3", 7, 44, Red, "none free: waits").Step(4, "r3", 48, Green, "").Bar("r3", 52, 88, Blue, "connection 1").
		Bar("s", 7, 88, Gray, "never more than two connections")
}

func l22Modes() *Fig {
	return NewMap("l22-modes", "Two members get along only if each accepts how the other one talks",
		"# Steps apart", "a=machine 0", "b=machine 1",
		"# Neighbours", "a2=machine 0", "b2=machine 1").
		Bar("a", 0, 24, Blue, "allowTLS").Bar("b", 0, 24, Orange, "requireTLS").
		Step(1, "a", 34, Red, "=calls in plain text: refused").Step(2, "b", 34, Green, "=calls with TLS: accepted").
		Bar("a2", 0, 24, Blue, "preferTLS").Bar("b2", 0, 24, Orange, "requireTLS").
		Step(3, "a2", 34, Green, "=calls with TLS: accepted").Step(4, "b2", 34, Green, "=calls with TLS: accepted")
}
