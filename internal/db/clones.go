package db

import (
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type CloneBot struct {
	BotID       int64  `bson:"bot_id"`
	Token       string `bson:"token"`
	UserID      int64  `bson:"user_id"`
	Username    string `bson:"username"`
	Name        string `bson:"name"`
	Support     string `bson:"support"`
	Channel     string `bson:"channel"`
	CustomThumb string `bson:"custom_thumb"`
	NoThumb     bool   `bson:"nothumb"`
}

func (db *Database) GetAllClones() ([]CloneBot, error) {
	ctx, cancel := db.ctx()
	defer cancel()

	cur, err := db.DB.Collection("clonebotdb").Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	var out []CloneBot
	for cur.Next(ctx) {
		var raw bson.M
		if err := cur.Decode(&raw); err != nil {
			continue
		}
		c := CloneBot{
			BotID:       toInt64(raw["bot_id"]),
			Token:       toString(raw["token"]),
			UserID:      toInt64(raw["user_id"]),
			Username:    toString(raw["username"]),
			Name:        toString(raw["name"]),
			Support:     toString(raw["support"]),
			Channel:     toString(raw["channel"]),
			CustomThumb: toString(raw["custom_thumb"]),
			NoThumb:     toBool(raw["nothumb"]),
		}
		if c.Token != "" {
			out = append(out, c)
		}
	}
	return out, nil
}

func (db *Database) GetCloneByID(botID int64) (CloneBot, bool) {
	ctx, cancel := db.ctx()
	defer cancel()

	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	var raw bson.M
	if err := db.DB.Collection("clonebotdb").FindOne(ctx, filter).Decode(&raw); err != nil {
		return CloneBot{}, false
	}
	return CloneBot{
		BotID:       toInt64(raw["bot_id"]),
		Token:       toString(raw["token"]),
		UserID:      toInt64(raw["user_id"]),
		Username:    toString(raw["username"]),
		Name:        toString(raw["name"]),
		Support:     toString(raw["support"]),
		Channel:     toString(raw["channel"]),
		CustomThumb: toString(raw["custom_thumb"]),
		NoThumb:     toBool(raw["nothumb"]),
	}, true
}

func (db *Database) SaveClone(c CloneBot) error {
	ctx, cancel := db.ctx()
	defer cancel()

	opts := options.UpdateOne().SetUpsert(true)
	_, err := db.DB.Collection("clonebotdb").UpdateOne(
		ctx,
		bson.M{"bot_id": c.BotID},
		bson.M{"$set": bson.M{
			"bot_id":   c.BotID,
			"token":    c.Token,
			"user_id":  c.UserID,
			"username": c.Username,
			"name":     c.Name,
		}},
		opts,
	)
	if err != nil {
		return err
	}

	_, _ = db.DB.Collection("cloneownerdb").UpdateOne(
		ctx,
		bson.M{"bot_id": c.BotID},
		bson.M{"$set": bson.M{"bot_id": c.BotID, "user_id": c.UserID}},
		opts,
	)
	if c.Username != "" {
		_, _ = db.DB.Collection("clonebotnamedb").UpdateOne(
			ctx,
			bson.M{"bot_id": c.BotID},
			bson.M{"$set": bson.M{"bot_id": c.BotID, "user_name": c.Username}},
			opts,
		)
	}
	return nil
}

func (db *Database) SetCloneThumb(botID int64, thumbURL string) error {
	ctx, cancel := db.ctx()
	defer cancel()

	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	_, err := db.DB.Collection("clonebotdb").UpdateOne(
		ctx,
		filter,
		bson.M{"$set": bson.M{"custom_thumb": strings.TrimSpace(thumbURL)}},
	)
	return err
}

func (db *Database) SetCloneNoThumb(botID int64, disabled bool) error {
	ctx, cancel := db.ctx()
	defer cancel()

	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	_, err := db.DB.Collection("clonebotdb").UpdateOne(
		ctx,
		filter,
		bson.M{"$set": bson.M{"nothumb": disabled}},
	)
	return err
}

func (db *Database) SetCloneInfo(botID int64, support, channel string) error {
	ctx, cancel := db.ctx()
	defer cancel()

	setFields := bson.M{}
	if strings.TrimSpace(support) != "" {
		setFields["support"] = strings.TrimSpace(support)
	}
	if strings.TrimSpace(channel) != "" {
		setFields["channel"] = strings.TrimSpace(channel)
	}
	if len(setFields) == 0 {
		return nil
	}
	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	_, err := db.DB.Collection("clonebotdb").UpdateOne(ctx, filter, bson.M{"$set": setFields})
	return err
}

func (db *Database) GetCloneChats(botID int64) []int64 {
	ctx, cancel := db.ctx()
	defer cancel()

	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	cur, err := db.DB.Collection("chatsc").Find(ctx, filter)
	if err != nil {
		return nil
	}
	defer cur.Close(ctx)

	var ids []int64
	for cur.Next(ctx) {
		var raw bson.M
		if err := cur.Decode(&raw); err == nil {
			cid := toInt64(raw["chat_id"])
			if cid != 0 {
				ids = append(ids, cid)
			}
		}
	}
	return ids
}

func (db *Database) DeleteClone(botID int64) error {
	ctx, cancel := db.ctx()
	defer cancel()

	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	_, err := db.DB.Collection("clonebotdb").DeleteMany(ctx, filter)
	_, _ = db.DB.Collection("cloneownerdb").DeleteMany(ctx, filter)
	_, _ = db.DB.Collection("clonebotnamedb").DeleteMany(ctx, filter)
	return err
}

func (db *Database) GetUserClones(userID int64) ([]CloneBot, error) {
	all, err := db.GetAllClones()
	if err != nil {
		return nil, err
	}
	var owned []CloneBot
	for _, c := range all {
		if c.UserID == userID {
			owned = append(owned, c)
		}
	}
	return owned, nil
}

func (db *Database) GetCloneOwner(botID int64) int64 {
	ctx, cancel := db.ctx()
	defer cancel()

	filter := bson.M{"bot_id": bson.M{"$in": bson.A{botID, fmt.Sprintf("%d", botID)}}}
	var raw bson.M
	if err := db.DB.Collection("cloneownerdb").FindOne(ctx, filter).Decode(&raw); err == nil {
		if uid := toInt64(raw["user_id"]); uid != 0 {
			return uid
		}
	}
	if err := db.DB.Collection("clonebotdb").FindOne(ctx, filter).Decode(&raw); err == nil {
		return toInt64(raw["user_id"])
	}
	return 0
}

func toInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int32:
		return int64(val)
	case int:
		return int64(val)
	case float64:
		return int64(val)
	case string:
		var n int64
		_, _ = fmt.Sscanf(strings.TrimSpace(val), "%d", &n)
		return n
	default:
		return 0
	}
}

func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

func toBool(v interface{}) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}
// END
