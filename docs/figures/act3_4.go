package figures

func l9Targeted() *Fig {
	return NewMap("l9-targeted", "A query with the shard key goes to one shard; a query without it goes to all of them",
		"# With the shard key", "q=query", "a=shard A", "b=shard B",
		"# Without it", "q2=query", "a2=shard A", "b2=shard B").
		Step(1, "q", 3, Green, "=player p0042").Arrow("q", 3, "a", 40, Green).Bar("a", 42, 74, Green, "p0000 to p1999: works").Bar("b", 42, 74, Gray, "p2000 to p3999: idle").
		Step(2, "q2", 3, Red, "=region asia").Arrow("q2", 3, "a2", 40, Red).Arrow("q2", 3, "b2", 40, Red).
		Bar("a2", 42, 74, Red, "works").Bar("b2", 42, 74, Red, "works")
}

func l9Growing() *Fig {
	return NewMap("l9-growing", "With a key that grows, every new document belongs to the last range, so one shard takes all writes",
		"# Key: the start time", "a=shard A", "b=shard B",
		"# Key: the player", "a2=shard A", "b2=shard B").
		Bar("a", 0, 34, Gray, "17:01 to 17:59").Bar("b", 0, 20, Gray, "to 17:00").Bar("b", 21, 48, Red, "18:00 to now").
		Step(1, "a", 90, Gray, "<no new match").Step(2, "b", 90, Red, "<every new match").
		Bar("a2", 0, 34, Green, "p0000 to p1999").Bar("b2", 0, 34, Green, "p2000 to p3999").
		Step(3, "a2", 90, Green, "<half of the new ones").Step(4, "b2", 90, Green, "<the other half")
}

func l10HotShard() *Fig {
	return NewMap("l10-hot-shard", "All events of one very large guild have one shard key value, so they cannot be divided and make one shard hot",
		"a=shard A", "b=shard B").
		Step(1, "a", 3, Green, "").Bar("a", 7, 37, Green, "guild-000 to guild-150").Note("a", 80, "=3 of 20 events").
		Step(2, "b", 3, Red, "").Bar("b", 7, 37, Blue, "guild-151 to guild-299").Bar("b", 38, 76, Red, "guild-world").Note("b", 80, "=17 of 20")
}

func l10Reshard() *Fig {
	return New("l10-reshard", "While the collection is copied, writes go on in the old copy; the new one has to catch up before the swap, or it lacks them",
		"g=game", "o=old copy", "n=new copy", "h=copy by hand").
		Bar("g", 0, 74, Blue, "writes").Bar("g", 75, 82, Gray, "").Bar("g", 83, 100, Blue, "writes").
		Bar("o", 0, 82, Blue, "takes the writes").
		Step(1, "n", 8, Orange, "").Bar("n", 11, 42, Orange, "copies").
		Step(2, "n", 46, Orange, "").Bar("n", 49, 75, Orange, "catches up").
		Step(3, "n", 79, Green, "").Bar("n", 83, 100, Green, "takes over").
		Bar("h", 11, 42, Orange, "copies").Step(4, "h", 46, Red, ">lacks what was written meanwhile")
}

func l11Resume() *Fig {
	return New("l11-resume", "A program that opens the stream without a token misses what happened while it was down; with the token of the last change it goes on where it was",
		"s=purchases", "n=without a token", "t=with a token").
		Log("s", 0, Cell{"1", Blue}, Cell{"2", Blue}, Cell{"3", Blue}).Log("s", 30, Cell{"4", Blue}, Cell{"5", Blue}, Cell{"6", Blue}).Log("s", 62, Cell{"7", Blue}, Cell{"8", Blue}).
		Log("n", 0, Cell{"1", Green}, Cell{"2", Green}, Cell{"3", Green}).Step(1, "n", 22, Red, ">crash").
		Step(2, "n", 58, Red, "<starts now").Log("n", 62, Cell{"7", Green}, Cell{"8", Green}).Note("n", 76, "_>4, 5, 6 are missed").
		Log("t", 0, Cell{"1", Green}, Cell{"2", Green}, Cell{"3", Green}).Crash("t", 22, "").
		Step(3, "t", 58, Green, "<starts after 3").Log("t", 62, Cell{"4", Green}, Cell{"5", Green}, Cell{"6", Green}, Cell{"7", Green}, Cell{"8", Green})
}

func l11TwoWrites() *Fig {
	return New("l11-two-writes", "A crash between the result and the place loses a change or counts it twice, depending on which was written first",
		"# Place first", "a=program", "# Result first", "b=program", "# Both as one", "c=program").
		Step(1, "a", 3, Blue, "").Bar("a", 6, 20, Blue, "place: 7").Crash("a", 26, ">crash").
		Step(2, "a", 50, Red, ">goes on after 7: 7 is never counted").
		Step(3, "b", 3, Blue, "").Bar("b", 6, 20, Blue, "count 7").Crash("b", 26, ">crash").
		Step(4, "b", 50, Red, ">goes on after 6: 7 is counted twice").
		Step(5, "c", 3, Green, "").Bar("c", 6, 34, Green, "count 7, place: 7").
		Step(6, "c", 50, Green, ">a crash undoes both, or neither")
}

func l12Gap() *Fig {
	return New("l12-gap", "Grouping makes windows only where there is data, so the time without heartbeats leaves no trace",
		"h=heartbeats", "g=only $group", "w=wanted").
		Ticks("h", 2, 26, 9, Blue).Ticks("h", 70, 96, 9, Blue).Step(1, "h", 48, Red, "the server is off").
		Log("g", 0, Cell{"20", Green}, Cell{"20", Green}).Log("g", 70, Cell{"20", Green}, Cell{"20", Green}).Step(2, "g", 48, Red, "no rows, and no question").
		Log("w", 0, Cell{"20", Green}, Cell{"20", Green}).Step(3, "w", 26, Green, "").Log("w", 32, Cell{"0", Orange}, Cell{"0", Orange}, Cell{"0", Orange}, Cell{"0", Orange}).Log("w", 70, Cell{"20", Green}, Cell{"20", Green})
}

func l13Moment() *Fig {
	return New("l13-moment", "find reads the collection and sees a change at once; a search asks mongot, which follows the changes and sees it a moment later",
		"g=game", "d=mongod", "t=mongot|search indexes").
		Step(1, "g", 3, Blue, ">inserts Kadramir").Arrow("g", 3, "d", 8, Blue).Bar("d", 9, 100, Green, "has Kadramir").
		Step(2, "g", 36, Green, ">find: there").Arrow("d", 32, "g", 35, Green).
		Bar("t", 0, 66, Gray, "does not know yet").Step(3, "g", 60, Red, "search: nothing").
		Arrow("d", 62, "t", 68, Orange).Step(4, "t", 70, Orange, "").Bar("t", 73, 100, Green, "has Kadramir")
}

func l13Filter() *Fig {
	return NewMap("l13-filter", "A filter after the search throws away most of the few results; a filter inside the search returns as many as were asked for",
		"# Filter after the search", "a=11 best", "# Filter in the search", "b=11 best").
		Step(1, "a", 3, Blue, "").Bar("a", 7, 34, Blue, "11 of the world").Flow("a", 35, 58, Red, "$match region").Step(2, "a", 62, Red, "=2 or 3 are left").
		Step(3, "b", 3, Green, "").Bar("b", 7, 34, Green, "11 of the region").Flow("b", 35, 58, Green, "").Step(4, "b", 62, Green, "=all 11")
}
