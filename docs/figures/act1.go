package figures

func l1Ordered() *Fig {
	return NewMap("l1-ordered", "An ordered bulk write stops at the first error; an unordered one goes on with the rest",
		"o=ordered|the default", "u=unordered").
		Step(1, "o", 3, Blue, "").Log("o", 7, Cell{"1", Green}, Cell{"2", Green}, Cell{"3: duplicate", Red}).
		Step(2, "o", 42, Red, "=stops: 4, 5, and 6 are never tried").
		Step(3, "u", 3, Blue, "").Log("u", 7, Cell{"1", Green}, Cell{"2", Green}, Cell{"3: duplicate", Red}, Cell{"4", Green}, Cell{"5", Green}, Cell{"6", Green}).
		Step(4, "u", 58, Green, "=one error, five writes")
}

func l2Race() *Fig {
	return New("l2-race", "Two threads read stock 1, both see an item left, and the second write removes the first buyer from the list",
		"a=thread A", "d=document", "b=thread B").
		Note("d", 4, "_stock 1, []").
		Step(1, "a", 8, Blue, ">reads: stock 1").Arrow("d", 4, "a", 7, Blue).
		Step(2, "b", 22, Orange, "_>reads: stock 1").Arrow("d", 18, "b", 21, Orange).
		Step(3, "a", 40, Blue, ">writes stock 0, [A]").Arrow("a", 40, "d", 46, Blue).Note("d", 49, ">stock 0, [A]").
		Step(4, "b", 58, Orange, "_>writes stock 0, [B]").Arrow("b", 58, "d", 70, Red).Note("d", 75, "_>stock 0, [B]").
		Step(5, "a", 86, Red, "told: it is yours")
}

func l2Instances() *Fig {
	return New("l2-instances", "Three instances share only the database; when one crashes before it answers, its player asks another one",
		"p=player", "i0=instance 0|own memory", "i1=instance 1|own memory", "d=document").
		Step(1, "p", 3, Blue, ">asks for the item").Arrow("p", 3, "i0", 8, Blue).
		Arrow("i0", 9, "d", 22, Blue).Step(2, "d", 24, Blue, "_the update is stored").
		Step(3, "i0", 38, Red, ">crash, no answer").
		Step(4, "p", 62, Orange, ">asks again").Arrow("p", 62, "i1", 73, Orange).
		Step(5, "i1", 74, Orange, "").Note("i1", 80, ">knows nothing of 0").
		Arrow("i1", 74, "d", 84, Green).Step(6, "d", 86, Green, "_the only shared memory")
}

func l4Shapes() *Fig {
	return NewMap("l4-shapes", "One document with all items is read and written as a whole; a subset or buckets keep every document small",
		"# Everything in one document", "one=player",
		"# Subset", "sub=player", "its=items",
		"# Buckets", "pl=player", "bu=buckets").
		Step(1, "one", 3, Red, "").Bar("one", 7, 90, Red, "4,000 items: 350 KB for every read and every write").
		Step(2, "sub", 3, Green, "").Bar("sub", 7, 40, Green, "the newest 20, the count").
		Step(3, "its", 3, Gray, "").Log("its", 7, Cell{"item", Gray}, Cell{"item", Gray}, Cell{"item", Gray}, Cell{"item", Gray}, Cell{"item", Gray}, Cell{"...", Gray}).
		Bar("pl", 7, 40, Gray, "name, level").
		Step(4, "bu", 3, Green, "").Log("bu", 7, Cell{"100 items", Green}, Cell{"100 items", Green}, Cell{"100 items", Green}, Cell{"37 items", Blue})
}

func l5Pipeline() *Fig {
	return NewMap("l5-pipeline", "Each stage hands on documents to the next; a filter at the start lets few through, a filter at the end lets all of them pass every stage",
		"# Filter first", "f=documents",
		"# Filter last", "l=documents").
		Step(1, "f", 2, Green, "").Bar("f", 5, 18, Green, "$match").Flow("f", 19, 29, Green, "few").
		Step(2, "f", 32, Blue, "").Bar("f", 35, 49, Blue, "$unwind").Flow("f", 50, 60, Green, "few").Bar("f", 61, 74, Blue, "$group").Flow("f", 75, 85, Green, "").Bar("f", 86, 98, Blue, "$out").
		Step(3, "l", 2, Red, "").Bar("l", 5, 19, Red, "$unwind").Flow("l", 20, 30, Red, "all").Bar("l", 31, 44, Red, "$group").Flow("l", 45, 55, Red, "all").
		Step(4, "l", 58, Red, "").Bar("l", 61, 74, Blue, "$match").Flow("l", 75, 85, Green, "").Bar("l", 86, 98, Blue, "$out")
}
