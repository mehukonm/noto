package db

import (
	"context"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ensureIndexes removes duplicate chat/user rows and creates unique indexes on
// chats.chat_id and users.user_id. Without them, parallel upserts could store
// the same chat twice, which inflated the chat and user counts.
func (db *Database) ensureIndexes() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	targets := []struct {
		col   *mongo.Collection
		field string
	}{
		{db.chatDB, "chat_id"},
		{db.userDB, "user_id"},
	}

	for _, t := range targets {
		removed, err := removeDuplicates(ctx, t.col, t.field)
		if err != nil {
			return err
		}
		if removed > 0 {
			slog.Info("[DB] Removed duplicate rows", "collection", t.col.Name(), "field", t.field, "removed", removed)
		}

		_, err = t.col.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: t.field, Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uniq_" + t.field),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// removeDuplicates keeps the first document per field value and deletes the rest.
func removeDuplicates(ctx context.Context, col *mongo.Collection, field string) (int, error) {
	cur, err := col.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.D{{Key: field, Value: bson.D{{Key: "$exists", Value: true}}}}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$" + field},
			{Key: "ids", Value: bson.D{{Key: "$push", Value: "$_id"}}},
		}}},
		{{Key: "$match", Value: bson.D{{Key: "ids.1", Value: bson.D{{Key: "$exists", Value: true}}}}}},
	})
	if err != nil {
		return 0, err
	}
	defer func() { _ = cur.Close(ctx) }()

	var groups []struct {
		IDs []bson.RawValue `bson:"ids"`
	}
	if err = cur.All(ctx, &groups); err != nil {
		return 0, err
	}

	removed := 0
	for _, g := range groups {
		extra := g.IDs[1:]
		res, derr := col.DeleteMany(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: extra}}}})
		if derr != nil {
			return removed, derr
		}
		removed += int(res.DeletedCount)
	}
	return removed, nil
}
