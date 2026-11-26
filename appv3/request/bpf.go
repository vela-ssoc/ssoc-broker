package request

type BPFCompile struct {
	Expr string `json:"expr" validate:"required,lte=10000"`
}
