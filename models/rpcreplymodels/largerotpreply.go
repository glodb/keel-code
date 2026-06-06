package rpcreplymodels

import (
	"errors"
	"fmt"
	"net/http"
)

// LargerOTPReply is the RPC response for keel-code.handle-larger-otp.
type LargerOTPReply struct {
	Error    string `json:"error,omitempty"`
	Code     int    `json:"code,omitempty"`
	HttpCode int32  `json:"httpCode,omitempty"`
	Email    string `json:"email,omitempty"`
	OTP      string `json:"otp,omitempty"`
}

func (r *LargerOTPReply) IsError() bool {
	if r.Error != "" || (r.HttpCode != 0 && r.HttpCode != http.StatusOK) {
		return true
	}
	return false
}

func (r *LargerOTPReply) GetError() error {
	if r.Error != "" {
		return errors.New(r.Error)
	}
	return fmt.Errorf("error code %d", r.Code)
}

func (r *LargerOTPReply) SetErrorReply(err error, localCode int, httpCode int) {
	r.Error = err.Error()
	r.Code = localCode
	r.HttpCode = int32(httpCode)
}

func (r *LargerOTPReply) SetHttpCode(code int) {
	r.HttpCode = int32(code)
}
