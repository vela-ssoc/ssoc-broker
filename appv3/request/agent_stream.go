package request

type AgentSubstreamKill struct {
	ObjectID
	StreamID uint64 `json:"stream_id,string" query:"stream_id"`
}
