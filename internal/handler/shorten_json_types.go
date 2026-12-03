package handler

type shortenJSONRequest struct {
	URL string `json:"url"`
}

type shortenJSONResponse struct {
	Result string `json:"result"`
}
