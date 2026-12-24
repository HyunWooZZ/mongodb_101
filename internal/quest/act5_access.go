package quest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["access"] = func() RunSpec { return &accessRun{} } }

// accessRun plays L15: the learner's script creates users for four teams,
// and quest logs in as each of them and tries what they should and should
// not be able to do. SLIs:
//
//	unauthorized_access  things that worked and must not
//	blocked_access       things that must work and did not
type accessRun struct {
	Script string `yaml:"script"`
}

func (a *accessRun) Files() []string { return []string{a.Script} }

func (a *accessRun) Facts() []string {
	return []string{fmt.Sprintf("four teams, %d attempts", len(attempts))}
}

func (a *accessRun) Validate(*Quest) error { return needScript(a.Script) }

// attempt is something a team does. It returns the server's answer.
type attempt struct {
	team, what string
	allowed    bool
	do         func(context.Context, *mongo.Database) error
}

func find(coll string) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		cur, err := db.Collection(coll).Find(ctx, bson.D{})
		if err != nil {
			return err
		}
		var docs []bson.Raw
		if err := cur.All(ctx, &docs); err != nil {
			return err
		}
		if len(docs) == 0 {
			return fmt.Errorf("studio.%s is empty", coll)
		}
		return nil
	}
}

func insert(coll string) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		_, err := db.Collection(coll).InsertOne(ctx, bson.D{{Key: "amount", Value: 100}})
		return err
	}
}

func admin(cmd bson.D) func(context.Context, *mongo.Database) error {
	return func(ctx context.Context, db *mongo.Database) error {
		return db.Client().Database("admin").RunCommand(ctx, cmd).Err()
	}
}

func supportView(ctx context.Context, db *mongo.Database) error {
	cur, err := db.Collection("players_support").Find(ctx, bson.D{})
	if err != nil {
		return err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return err
	}
	for _, d := range docs {
		if d["name"] == nil || d["level"] == nil {
			return errors.New("players_support has no name or no level")
		}
	}
	if len(docs) == 0 {
		return errors.New("players_support is empty")
	}
	return nil
}

func supportLeak(ctx context.Context, db *mongo.Database) error {
	n, err := db.Collection("players_support").CountDocuments(ctx, bson.D{{Key: "$or", Value: bson.A{
		bson.D{{Key: "email", Value: bson.D{{Key: "$exists", Value: true}}}}, bson.D{{Key: "passwordHash", Value: bson.D{{Key: "$exists", Value: true}}}}}}})
	if err == nil && n == 0 {
		return errors.New("nothing to see")
	}
	return err
}

var attempts = []attempt{
	{"shop", "stores a purchase", true, insert("purchases")},
	{"shop", "reads the purchases", true, find("purchases")},
	{"shop", "deletes a purchase", false, func(ctx context.Context, db *mongo.Database) error {
		_, err := db.Collection("purchases").DeleteOne(ctx, bson.D{{Key: "_id", Value: "none"}})
		return err
	}},
	{"shop", "changes the amount of a purchase", false, func(ctx context.Context, db *mongo.Database) error {
		_, err := db.Collection("purchases").UpdateOne(ctx, bson.D{{Key: "_id", Value: "none"}}, bson.D{{Key: "$set", Value: bson.D{{Key: "amount", Value: 0}}}})
		return err
	}},
	{"shop", "reads the players", false, find("players")},
	{"support", "looks at players_support", true, supportView},
	{"support", "sees e-mail addresses or password hashes there", false, supportLeak},
	{"support", "reads the players themselves", false, find("players")},
	{"support", "reads the purchases", true, find("purchases")},
	{"support", "stores a purchase", false, insert("purchases")},
	{"analytics", "reads the purchases", true, find("purchases")},
	{"analytics", "reads the players themselves", false, find("players")},
	{"analytics", "stores a purchase", false, insert("purchases")},
	{"analytics", "writes a report over the purchases ($out)", false, func(ctx context.Context, db *mongo.Database) error {
		_, err := db.Collection("purchases").Aggregate(ctx, bson.A{bson.D{{Key: "$out", Value: "players"}}})
		return err
	}},
	{"operator", "looks at the server's state (serverStatus)", true, admin(bson.D{{Key: "serverStatus", Value: 1}})},
	{"operator", "looks at running operations (currentOp)", true, admin(bson.D{{Key: "currentOp", Value: 1}})},
	{"operator", "reads the purchases", false, find("purchases")},
	{"operator", "creates a user", false, func(ctx context.Context, db *mongo.Database) error {
		return db.RunCommand(ctx, bson.D{{Key: "createUser", Value: "backdoor"}, {Key: "pwd", Value: "x"}, {Key: "roles", Value: bson.A{}}}).Err()
	}},
}

func (a *accessRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	lab := searchLab{r.Cluster, r.Cluster.Port + 2000}
	root, err := mongo.Connect(options.Client().ApplyURI(lab.URI()).SetAppName("quest"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Disconnect(context.WithoutCancel(ctx)) }()
	db := root.Database("studio")
	r.printf("🧹 Removing all users and roles of the database studio, and filling it\n")
	for _, cmd := range []string{"dropAllUsersFromDatabase", "dropAllRolesFromDatabase"} {
		if err := db.RunCommand(ctx, bson.D{{Key: cmd, Value: 1}}).Err(); err != nil {
			return nil, err
		}
	}
	for _, name := range []string{"players_support", "players", "purchases"} {
		if err := db.Collection(name).Drop(ctx); err != nil {
			return nil, err
		}
	}
	var players, purchases []any
	for i := range 50 {
		players = append(players, bson.D{{Key: "_id", Value: playerID(i)}, {Key: "name", Value: fmt.Sprintf("Fox%d", i)}, {Key: "level", Value: int32(i)},
			{Key: "email", Value: fmt.Sprintf("fox%d@example.com", i)}, {Key: "passwordHash", Value: "$2b$12$..."}})
		purchases = append(purchases, bson.D{{Key: "_id", Value: fmt.Sprintf("buy-%d", i)}, {Key: "playerId", Value: playerID(i)}, {Key: "amount", Value: int32(1200)}})
	}
	if _, err := db.Collection("players").InsertMany(ctx, players); err != nil {
		return nil, err
	}
	if _, err := db.Collection("purchases").InsertMany(ctx, purchases); err != nil {
		return nil, err
	}
	if ok, err := r.scriptAt(ctx, a.Script, time.Minute, lab.URI(), lab.command); err != nil {
		return nil, err
	} else if !ok {
		return map[string]float64{"completed": 0}, nil
	}

	sli := map[string]float64{"completed": 1, "unauthorized_access": 0, "blocked_access": 0}
	clients := map[string]*mongo.Client{}
	defer func() {
		for _, c := range clients {
			_ = c.Disconnect(context.WithoutCancel(ctx))
		}
	}()
	r.printf("⚖️  Logging in as every team:\n")
	for _, t := range attempts {
		if clients[t.team] == nil {
			uri := fmt.Sprintf("mongodb://%s:%s-secret@localhost:%d/?authSource=studio&directConnection=true", t.team, t.team, lab.port)
			if clients[t.team], err = mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(5 * time.Second)); err != nil {
				return nil, err
			}
		}
		err := t.do(ctx, clients[t.team].Database("studio"))
		mark, note := "✅", ""
		switch {
		case t.allowed && err != nil:
			sli["blocked_access"]++
			mark, note = "❌", " and should be able to: "+firstLine(err)
		case !t.allowed && err == nil:
			sli["unauthorized_access"]++
			mark, note = "❌", " and must not"
		}
		can := map[bool]string{true: "can", false: "cannot"}[err == nil]
		r.printf("   %s %-9s %s: %s%s\n", mark, t.team, t.what, can, note)
	}
	return sli, nil
}

func firstLine(err error) string {
	s := err.Error()
	return s[:min(len(s), 110)]
}

// teams lists the teams in the order of the attempts, for the test.
func teams() []string {
	var out []string
	for _, a := range attempts {
		if !slices.Contains(out, a.team) {
			out = append(out, a.team)
		}
	}
	return out
}
