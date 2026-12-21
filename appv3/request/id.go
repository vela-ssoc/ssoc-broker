package request

import "go.mongodb.org/mongo-driver/v2/bson"

type StringID struct {
	ID string `json:"id" query:"id" form:"id" param:"id" validate:"required"`
}

type Int64ID struct {
	ID int64 `json:"id" query:"id" form:"id" param:"id" validate:"required"`
}

type Int64IDs struct {
	ID []int64 `json:"id" query:"id" form:"id" param:"id" validate:"gte=1,dive,required"`
}

type ObjectIDs struct {
	ID []string `json:"id" query:"id" form:"id" param:"id" validate:"gte=1,dive,required,mongodb"`
}

func (o ObjectIDs) OIDs() []bson.ObjectID {
	ret := make([]bson.ObjectID, 0, len(o.ID))
	for _, id := range o.ID {
		oid, _ := bson.ObjectIDFromHex(id)
		ret = append(ret, oid)
	}

	return ret
}

type Tags struct {
	Tag []string `json:"tag" query:"tag" form:"tag" param:"tag" validate:"gte=1,dive,required"`
}

type ObjectID struct {
	ID string `json:"id" query:"id" form:"id" param:"id" validate:"required,mongodb"`
}

func (o ObjectID) OID() bson.ObjectID {
	id, _ := bson.ObjectIDFromHex(o.ID)
	return id
}
