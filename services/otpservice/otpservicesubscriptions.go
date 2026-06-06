package otpservice

import (
	"fmt"
	"net/http"

	"keel-code/models/jsonmodels"
	"keel-code/models/rpcreplymodels"
	keelcodecommon "keel-code/settings/common"

	"github.com/bytedance/sonic"
	"github.com/glodb/keel/models/notificationmodels"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/logger"
	"github.com/glodb/keel/settings/notificationsettings"
	"github.com/nats-io/nats.go"
)

// OTPServiceSubscriptions handles inbound NATS messages for the OTP service.
type OTPServiceSubscriptions struct {
	notificationSender *notificationsettings.Notifications
}

// Init initializes subscription handlers and the email sender.
func (os *OTPServiceSubscriptions) Init() {
	os.notificationSender = notificationsettings.NewNotifications(configmanager.GetInstance().NotificationSender.MaxConnections)
}

// HandleOTP receives batched OTP messages from keel-code.handle-otp, sends email, and logs to console.
func (os *OTPServiceSubscriptions) HandleOTP(msg *nats.Msg) {
	var messages []jsonmodels.OTPMessage
	if err := sonic.Unmarshal(msg.Data, &messages); err != nil {
		logger.Log().Error("failed to unmarshal OTP message", logger.ErrorField("error", err))
		return
	}

	for _, item := range messages {
		fmt.Printf("[OTP SERVICE] email=%s otp=%s\n", item.Email, item.OTP)
		logger.Log().Info("OTP received",
			logger.StringField("email", item.Email),
			logger.StringField("otp", item.OTP),
		)
		os.sendOTPEmail(item.Email, item.OTP)
	}
}

func (os *OTPServiceSubscriptions) sendOTPEmail(email, otp string) {

	title := "OTP Verification"
	body := fmt.Sprintf("<p>Your verification OTP is <strong>%s</strong></p>", otp)

	emailController, err := os.notificationSender.CreateController(notificationsettings.SENDEMAIL)
	if err != nil {
		logger.Log().Error("failed to create email controller", logger.ErrorField("error", err))
		return
	}

	if err := emailController.Send([]notificationmodels.NotiResponseModels{
		{
			Title: title,
			Body:  body,
			Destination: []notificationmodels.NotificationData{
				{Email: email},
			},
		},
	}); err != nil {
		logger.Log().Error("failed to send OTP email",
			logger.StringField("email", email),
			logger.ErrorField("error", err),
		)
		return
	}

	logger.Log().Info("OTP email sent", logger.StringField("email", email))
}

// HandleLargerOTP handles a single RPC request and replies with an 8-digit OTP.
func (os *OTPServiceSubscriptions) HandleLargerOTP(msg *nats.Msg) {
	var req jsonmodels.SendOTPRequest
	reply := rpcreplymodels.LargerOTPReply{}

	if err := sonic.Unmarshal(msg.Data, &req); err != nil {
		reply.SetErrorReply(err, 0, http.StatusBadRequest)
		os.respondRPC(msg, reply)
		return
	}

	otp, err := keelcodecommon.GenerateLargerOTP()
	if err != nil {
		reply.SetErrorReply(err, 0, http.StatusInternalServerError)
		os.respondRPC(msg, reply)
		return
	}

	reply.Email = req.Email
	reply.OTP = otp
	reply.SetHttpCode(http.StatusOK)

	fmt.Printf("[OTP SERVICE RPC] email=%s otp=%s\n", req.Email, otp)
	logger.Log().Info("Larger OTP generated via RPC",
		logger.StringField("email", req.Email),
		logger.StringField("otp", otp),
	)

	os.respondRPC(msg, reply)
}

func (os *OTPServiceSubscriptions) respondRPC(msg *nats.Msg, reply rpcreplymodels.LargerOTPReply) {
	data, err := sonic.Marshal(reply)
	if err != nil {
		logger.Log().Error("failed to marshal RPC reply", logger.ErrorField("error", err))
		return
	}
	if err := msg.Respond(data); err != nil {
		logger.Log().Error("failed to send RPC reply", logger.ErrorField("error", err))
	}
}
