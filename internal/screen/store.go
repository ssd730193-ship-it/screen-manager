package screen

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Store struct {
	screens *mongo.Collection
}

type Summary struct {
	ID       string `json:"id" bson:"_id"`
	Slug     string `json:"slug" bson:"slug"`
	Revision int64  `json:"revision" bson:"revision"`
}

func Open(ctx context.Context, db *mongo.Database) (*Store, error) {
	col := db.Collection("screens")
	_, err := col.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "slug", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "owner", Value: 1}, {Key: "slug", Value: 1}}},
	})
	if err != nil {
		return nil, err
	}
	return &Store{screens: col}, nil
}

func (st *Store) Create(ctx context.Context, s *Screen) error {
	s.ID = bson.NewObjectID().Hex()
	_, err := st.screens.InsertOne(ctx, s)
	if mongo.IsDuplicateKeyError(err) {
		return ErrSlugTaken
	}
	return err
}

func (st *Store) List(ctx context.Context, owner, after string) ([]Summary, error) {
	opts := options.Find().SetSort(bson.D{{Key: "slug", Value: 1}}).SetLimit(50).
		SetProjection(bson.M{"slug": 1, "revision": 1})
	cur, err := st.screens.Find(ctx, bson.M{"owner": owner, "slug": bson.M{"$gt": after}}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	list := []Summary{}
	if err := cur.All(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (st *Store) Get(ctx context.Context, owner, id string) (*Screen, error) {
	var s Screen
	err := st.screens.FindOne(ctx, bson.M{"_id": id, "owner": owner}).Decode(&s)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &s, err
}

func (st *Store) Published(ctx context.Context, slug string) (Version, error) {
	var s Screen
	opts := options.FindOne().SetProjection(bson.M{"components": 0, "versions": bson.M{"$slice": 1}})
	err := st.screens.FindOne(ctx, bson.M{"slug": slug}, opts).Decode(&s)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Version{}, ErrNotFound
	}
	if err != nil {
		return Version{}, err
	}
	if len(s.Versions) == 0 {
		return Version{}, ErrNotFound
	}
	return s.Versions[0], nil
}

func condition(s *Screen) bson.M {
	return bson.M{"_id": s.ID, "owner": s.Owner, "revision": s.Revision}
}

func (st *Store) Save(ctx context.Context, s *Screen) error {
	// Проверка ревизии и замена документа происходят атомарно в MongoDB.
	next := *s
	next.Revision++
	result, err := st.screens.ReplaceOne(ctx, condition(s), &next)
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return ErrConflict
	}
	*s = next
	return nil
}

func (st *Store) Delete(ctx context.Context, s *Screen) error {
	result, err := st.screens.DeleteOne(ctx, condition(s))
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return ErrConflict
	}
	return nil
}
