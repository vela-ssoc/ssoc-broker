package request

import "go.mongodb.org/mongo-driver/v2/bson"

type AgentTaskReload struct {
	ID          bson.ObjectID `json:"id"`
	SubstanceID bson.ObjectID `json:"substance_id"`
}
