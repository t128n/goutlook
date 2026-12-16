package api

import (
	"encoding/json"
	"strings"

	"goutlook/internal/msoutlook/authguards"
	"goutlook/internal/msoutlook/types"
	"goutlook/internal/msoutlook/utils"
)

type GraphRequestOptions struct {
	Method  string
	Body    any
	HasBody bool
	Headers map[string]string
}

func GraphRequest(path string, options ...GraphRequestOptions) types.Result[any] {
	var opts GraphRequestOptions
	if len(options) > 0 {
		opts = options[0]
	}
	tokenResult := authguards.RequireApiTokenAsync()
	if !tokenResult.OK {
		return types.Err[any](tokenResult.Err)
	}
	token := tokenResult.Value.Token
	baseURL := tokenResult.Value.BaseURL
	var url string
	if strings.HasPrefix(path, "http") {
		url = path
	} else {
		if strings.HasPrefix(path, "/") {
			url = baseURL + path
		} else {
			url = baseURL + "/" + path
		}
	}
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Accept":        "application/json",
	}
	for k, v := range opts.Headers {
		headers[k] = v
	}
	method := opts.Method
	if method == "" {
		method = "GET"
	}
	var bodyBytes []byte
	if opts.HasBody {
		headers["Content-Type"] = "application/json"
		payload := opts.Body
		if IsExchangeRestBaseURL(baseURL) {
			payload = ToExchangeRestPayload(opts.Body)
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return types.Err[any](types.CreateError(types.Unknown, err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(false)}))
		}
		bodyBytes = encoded
	}
	res := utils.HTTPRequest(url, utils.HttpOptions{
		Method:  method,
		Headers: headers,
		Body:    bodyBytes,
	})
	if !res.OK {
		return types.Err[any](res.Err)
	}
	return types.Ok(res.Value.Data)
}
