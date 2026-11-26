package request

type ThirdFileList struct {
	Customized string `json:"customized" query:"customized"`
	Pattern    string `json:"pattern"    query:"pattern"`
}

type ThirdFileDownload struct {
	Name string `json:"name" query:"name" validate:"required,lte=255"`
	Hash string `json:"hash" query:"hash"`
}
