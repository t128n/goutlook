package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"goutlook/internal/msoutlook/types"
)

type HttpOptions struct {
	Method           string
	Headers          map[string]string
	Body             []byte
	TimeoutMs        int
	MaxRetries       int
	RetryBaseDelayMs int
	RetryMaxDelayMs  int
}

type HttpResponse struct {
	Status  int
	Headers http.Header
	Data    any
}

var rateLimitedUntil atomic.Int64

func HTTPRequest(url string, options HttpOptions) types.Result[HttpResponse] {
	timeoutMs := options.TimeoutMs
	if timeoutMs == 0 {
		timeoutMs = 30000
	}
	maxRetries := options.MaxRetries
	if maxRetries == 0 {
		maxRetries = 3
	}
	retryBaseDelayMs := options.RetryBaseDelayMs
	if retryBaseDelayMs == 0 {
		retryBaseDelayMs = 1000
	}
	retryMaxDelayMs := options.RetryMaxDelayMs
	if retryMaxDelayMs == 0 {
		retryMaxDelayMs = 10000
	}

	if until := rateLimitedUntil.Load(); until != 0 && time.Now().UnixMilli() < until {
		waitMs := until - time.Now().UnixMilli()
		waitSeconds := int64(math.Ceil(float64(waitMs) / 1000.0))
		return types.Err[HttpResponse](types.CreateError(
			types.RateLimited,
			fmt.Sprintf("Rate limited. Retry after %ds", waitSeconds),
			types.ErrorOptions{Retryable: types.BoolPtr(true), RetryAfterMs: types.Int64Ptr(waitMs)},
		))
	}

	var lastError *types.McpError
	for attempt := 1; attempt <= maxRetries; attempt++ {
		result := fetchWithTimeout(url, options, timeoutMs)
		if result.OK {
			return result
		}
		lastError = result.Err
		if result.Err.Code == types.RateLimited && result.Err.RetryAfterMs != nil && *result.Err.RetryAfterMs > 0 {
			rateLimitedUntil.Store(time.Now().UnixMilli() + *result.Err.RetryAfterMs)
		}
		if !result.Err.Retryable || attempt == maxRetries {
			return result
		}
		baseDelay := math.Min(float64(retryBaseDelayMs)*math.Pow(2, float64(attempt-1)), float64(retryMaxDelayMs))
		delay := baseDelay * (0.5 + rand.Float64()*0.5)
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}
	if lastError == nil {
		lastError = types.CreateError(types.Unknown, "Request failed")
	}
	return types.Err[HttpResponse](lastError)
}

func fetchWithTimeout(url string, options HttpOptions, timeoutMs int) types.Result[HttpResponse] {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	var bodyReader io.Reader
	if options.Body != nil {
		bodyReader = bytes.NewReader(options.Body)
	}
	req, err := http.NewRequestWithContext(ctx, options.Method, url, bodyReader)
	if err != nil {
		return types.Err[HttpResponse](types.CreateError(types.Unknown, err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(false)}))
	}
	for key, value := range options.Headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return classifyTransportError(ctx, err, timeoutMs)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		retryAfterMs := types.ExtractRetryAfter(resp.Header)
		errorBytes, _ := io.ReadAll(resp.Body)
		errorText := string(errorBytes)
		fallback := http.StatusText(resp.StatusCode)
		if fallback == "" {
			fallback = resp.Status
		}
		detail := errorText
		if detail == "" {
			detail = fallback
		}
		message := fmt.Sprintf("HTTP %d: %s", resp.StatusCode, detail)
		opts := types.ErrorOptions{}
		if retryAfterMs != nil {
			opts.RetryAfterMs = retryAfterMs
		}
		return types.Err[HttpResponse](types.CreateError(types.ClassifyHTTPError(resp.StatusCode, errorText), message, opts))
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	var data any
	if strings.Contains(contentType, "application/json") {
		textBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return types.Err[HttpResponse](types.CreateError(types.Unknown, err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(false)}))
		}
		if len(textBytes) > 0 {
			if err := json.Unmarshal(textBytes, &data); err != nil {
				return types.Err[HttpResponse](types.CreateError(
					types.APISchemaChanged,
					fmt.Sprintf("Invalid JSON in API response: %v", err),
					types.ErrorOptions{Retryable: types.BoolPtr(false)},
				))
			}
		} else {
			data = map[string]any{}
		}
	} else {
		textBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return types.Err[HttpResponse](types.CreateError(types.Unknown, err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(false)}))
		}
		data = string(textBytes)
	}
	return types.Ok(HttpResponse{Status: resp.StatusCode, Headers: resp.Header, Data: data})
}

func classifyTransportError(ctx context.Context, err error, timeoutMs int) types.Result[HttpResponse] {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return types.Err[HttpResponse](types.CreateError(
			types.Timeout,
			fmt.Sprintf("Request timed out after %dms", timeoutMs),
			types.ErrorOptions{Retryable: types.BoolPtr(true)},
		))
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return types.Err[HttpResponse](types.CreateError(
			types.Timeout,
			fmt.Sprintf("Request timed out after %dms", timeoutMs),
			types.ErrorOptions{Retryable: types.BoolPtr(true)},
		))
	}
	msg := err.Error()
	if strings.Contains(msg, "ECONNRESET") || strings.Contains(msg, "ETIMEDOUT") || strings.Contains(msg, "ENOTFOUND") || errors.As(err, &netErr) {
		return types.Err[HttpResponse](types.CreateError(
			types.NetworkError,
			msg,
			types.ErrorOptions{Retryable: types.BoolPtr(true)},
		))
	}
	return types.Err[HttpResponse](types.CreateError(types.Unknown, msg, types.ErrorOptions{Retryable: types.BoolPtr(false)}))
}
