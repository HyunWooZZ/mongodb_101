package quest

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestGradeImport(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	truth := map[string]player{}
	for _, id := range []string{"right", "small", "double", "text", "stale", "missing"} {
		truth[id] = player{name: "Fox1", joined: at, gold: 7, premium: true}
	}
	doc := func(id string, joined, gold any) bson.Raw {
		b, err := bson.Marshal(bson.D{{Key: "_id", Value: id}, {Key: "name", Value: "Fox1"}, {Key: "joinedAt", Value: joined}, {Key: "gold", Value: gold}, {Key: "premium", Value: true}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sli, _ := gradeImport(truth, []bson.Raw{
		doc("right", at, int64(7)), doc("small", at, int32(7)), doc("double", at, 7.0),
		doc("text", "2026-01-02", int64(7)), doc("stale", at, int64(6)), doc("nobody", at, int64(7)),
	})
	for name, want := range map[string]float64{"missing_players": 1, "wrong_types": 2, "stale_players": 1, "unknown_players": 1} {
		if sli[name] != want {
			t.Errorf("%s = %v, want %v", name, sli[name], want)
		}
	}
}
