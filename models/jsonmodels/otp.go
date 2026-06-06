package jsonmodels

// SendOTPRequest is the HTTP body for POST /sendOtp.
type SendOTPRequest struct {
	Email string `json:"email" validate:"required,email" field:"email"`
}

// OTPMessage is published on the keel-code.handle-otp NATS topic.
type OTPMessage struct {
	Email string `json:"email"`
	OTP   string `json:"otp"`
}

// LargerOTPResponse is returned by POST /sendLargerOtp after an RPC call to the OTP service.
type LargerOTPResponse struct {
	Email string `json:"email"`
	OTP   string `json:"otp"`
}
