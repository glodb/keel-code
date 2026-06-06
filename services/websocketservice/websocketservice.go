package websocketservice

import (
	"net/http"

	"keel-code/models/jsonmodels"

	"github.com/glodb/keel/middlewares/middlewareregistry"
	"github.com/glodb/keel/models/socketmodels"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/logger"
	"github.com/glodb/keel/settings/service"
	"github.com/glodb/keel/settings/servicehandler"
	"github.com/glodb/keel/settings/serviceutils"
	socketio "github.com/glodb/keel/settings/socket.io"
	socketioLib "github.com/googollee/go-socket.io"
	"github.com/rs/xid"
)

// WebSocketService exposes Socket.IO for real-time chat-style messaging.
type WebSocketService struct{}

func init() {
	servicehandler.Register("websocketservice", func() servicehandler.ServiceBase {
		return &WebSocketService{}
	})
}

func sessionFrom(sock socketioLib.Conn) *socketio.SocketSession {
	if sock == nil || sock.Context() == nil {
		return nil
	}
	return sock.Context().(*socketio.SocketSession)
}

func (s *WebSocketService) Run() error {
	svc := service.GetInstance()

	svc.OnSocketConnect(func(c *socketio.SocketSession) {
		c.UserId = xid.New().String()
		logger.Log().Info("socket connected",
			logger.StringField("userId", c.UserId),
			logger.StringField("sessionId", c.Conn().ID()),
		)
		c.SendEvent("connected", socketmodels.SocketReturn{
			HttpResponseCode: http.StatusOK,
			Data: map[string]string{
				"userId":    c.UserId,
				"sessionId": c.Conn().ID(),
			},
		})
	})

	svc.OnSocketDisconnect(func(c *socketio.SocketSession, reason string) {
		logger.Log().Info("socket disconnected",
			logger.StringField("userId", c.UserId),
			logger.StringField("reason", reason),
		)
	})

	svc.OnSocketError(func(c *socketio.SocketSession, err error) {
		logger.Log().Error("socket error",
			logger.ErrorField("error", err),
			logger.StringField("userId", c.UserId),
		)
	})

	svc.RegisterSocketRawEvent("identify", func(sock socketioLib.Conn, payload jsonmodels.IdentifyPayload) {
		c := sessionFrom(sock)
		if c == nil {
			return
		}
		if payload.UserID == "" {
			c.SendEvent("error", socketmodels.SocketReturn{
				HttpResponseCode: http.StatusBadRequest,
				ErrorMessage:     "invalid identify payload",
			})
			return
		}
		c.UserId = payload.UserID
		svc.GetSocket().RegisterUserSession(c)
		c.SendEvent("identified", socketmodels.SocketReturn{
			HttpResponseCode: http.StatusOK,
			Data:             map[string]string{"userId": c.UserId},
		})
	})

	svc.RegisterSocketRawEvent("joinRoom", func(sock socketioLib.Conn, payload jsonmodels.JoinRoomPayload) {
		c := sessionFrom(sock)
		if c == nil {
			return
		}
		if payload.RoomID == "" {
			c.SendEvent("error", socketmodels.SocketReturn{
				HttpResponseCode: http.StatusBadRequest,
				ErrorMessage:     "invalid joinRoom payload",
			})
			return
		}
		svc.GetSocket().JoinRoom(c, payload.RoomID)
		logger.Log().Info("socket joined room",
			logger.StringField("userId", c.UserId),
			logger.StringField("roomId", payload.RoomID),
		)
		c.SendEvent("joined", socketmodels.SocketReturn{
			HttpResponseCode: http.StatusOK,
			Data:             payload.RoomID,
		})
	})

	svc.RegisterSocketRawEvent("chat", func(sock socketioLib.Conn, payload jsonmodels.ChatPayload) {
		c := sessionFrom(sock)
		if c == nil {
			return
		}
		if payload.RoomID == "" || payload.Message == "" {
			c.SendEvent("error", socketmodels.SocketReturn{
				HttpResponseCode: http.StatusBadRequest,
				ErrorMessage:     "invalid chat payload",
			})
			return
		}

		out := map[string]string{
			"roomId":  payload.RoomID,
			"userId":  c.UserId,
			"message": payload.Message,
		}
		logger.Log().Info("chat message",
			logger.StringField("userId", c.UserId),
			logger.StringField("roomId", payload.RoomID),
			logger.StringField("message", payload.Message),
		)

		reply := socketmodels.SocketReturn{
			HttpResponseCode: http.StatusOK,
			Data:             out,
		}
		svc.GetSocket().BroadcastToRoom("chat", payload.RoomID, reply)
		// Echo to sender as well (room broadcast excludes sender until joined).
		c.SendEvent("chat", reply)
	})

	svc.OnSocketMessage(func(c *socketio.SocketSession, m socketmodels.Message) {
		logger.Log().Info("socketMessage received",
			logger.StringField("userId", c.UserId),
			logger.StringField("roomId", m.RoomId),
			logger.StringField("content", m.Content),
		)
		if m.RoomId != "" {
			svc.GetSocket().JoinRoom(c, m.RoomId)
			reply := socketmodels.SocketReturn{
				HttpResponseCode: http.StatusOK,
				Data: map[string]string{
					"roomId":  m.RoomId,
					"userId":  c.UserId,
					"content": m.Content,
				},
			}
			svc.GetSocket().BroadcastToRoom("socketMessage", m.RoomId, reply)
			c.SendEvent("socketMessage", reply)
		}
		c.SendEvent("ack", socketmodels.SocketReturn{
			HttpResponseCode: http.StatusOK,
			Data:             "received: " + m.Content,
		})
	})

	svc.Run(
		configmanager.GetInstance().MicroServiceName,
		service.SERVICE_TYPE_HTTP|service.SERVICE_TYPE_SOCKET|service.SERVICE_TYPE_SIMPLE,
		&WebSocketServiceSubscriptions{},
		middlewareregistry.GetInstance().GetMiddlewares(configmanager.GetInstance().MicroServiceName),
	)
	return nil
}

func (s *WebSocketService) Stop() {
	serviceutils.GetInstance().Shutdown()
}
