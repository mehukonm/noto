package db

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Users represents a user document in the database (supports both user_id and legacy _id).
type Users struct {
	ID       int64 `bson:"user_id"`
	LegacyID int64 `bson:"_id"`
}

func (u *Users) resolvedID() int64 {
	if u.ID > 0 {
		return u.ID
	}
	if u.LegacyID > 0 {
		return u.LegacyID
	}
	return 0
}

// AddUser adds a new user to the database if they do not already exist.
func (db *Database) AddUser(userID int64) error {
	key := toKey(userID)
	if _, ok := db.userCache.Get(key); ok {
		return nil
	}

	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.userDB.UpdateOne(ctx,
		bson.M{"user_id": userID},
		bson.M{"$setOnInsert": bson.M{"user_id": userID}},
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return err
	}

	db.userCache.Set(key, &Users{ID: userID})
	return nil
}

// RemoveUser removes a user from the database and cache.
func (db *Database) RemoveUser(userID int64) error {
	ctx, cancel := db.ctx()
	defer cancel()

	_, err := db.userDB.DeleteMany(ctx, bson.M{
		"$or": []bson.M{
			{"user_id": userID},
			{"_id": userID},
		},
	})
	if err != nil {
		return err
	}

	db.userCache.Delete(toKey(userID))
	return nil
}

// IsUserExist checks if a user exists in the database.
func (db *Database) IsUserExist(userID int64) (bool, error) {
	key := toKey(userID)
	if _, ok := db.userCache.Get(key); ok {
		return true, nil
	}

	ctx, cancel := db.ctx()
	defer cancel()

	var user Users
	err := db.userDB.FindOne(ctx, bson.M{
		"$or": []bson.M{
			{"user_id": userID},
			{"_id": userID},
		},
	}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	} else if err != nil {
		return false, err
	}

	if id := user.resolvedID(); id > 0 {
		user.ID = id
	}
	db.userCache.Set(key, &user)
	return true, nil
}

func collectUsersFromCollection(ctx context.Context, coll *mongo.Collection, seen map[int64]struct{}, db *Database) {
	if coll == nil {
		return
	}
	cursor, err := coll.Find(ctx, bson.M{})
	if err != nil {
		return
	}
	defer func() { _ = cursor.Close(ctx) }()

	for cursor.Next(ctx) {
		var raw bson.M
		if err := cursor.Decode(&raw); err != nil {
			continue
		}
		var uid int64
		for _, field := range []string{"user_id", "_id", "id"} {
			if val, ok := raw[field]; ok {
				switch v := val.(type) {
				case int64:
					uid = v
				case int32:
					uid = int64(v)
				case int:
					uid = int64(v)
				case float64:
					uid = int64(v)
				}
				if uid > 0 {
					break
				}
			}
		}
		if uid <= 0 {
			continue
		}
		if _, exists := seen[uid]; !exists {
			seen[uid] = struct{}{}
			db.userCache.Set(toKey(uid), &Users{ID: uid})
		}
	}
}

// GetAllUsers retrieves all user IDs across current and legacy Python bot collections.
func (db *Database) GetAllUsers() ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	seen := make(map[int64]struct{}, 8000)

	// 1. Primary userDB collection
	collectUsersFromCollection(ctx, db.userDB, seen, db)

	// 2. Legacy Python collections in the same database (tgusers, users, served_users)
	if db.userDB != nil && db.userDB.Database() != nil {
		mongoDB := db.userDB.Database()
		for _, legacyName := range []string{"tgusers", "users", "served_users"} {
			if legacyName == db.userDB.Name() {
				continue
			}
			collectUsersFromCollection(ctx, mongoDB.Collection(legacyName), seen, db)
		}
	}

	users := make([]int64, 0, len(seen))
	for uid := range seen {
		users = append(users, uid)
	}
	return users, nil
}
