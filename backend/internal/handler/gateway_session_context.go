package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func newGatewaySessionContext(c *gin.Context, apiKeyID int64) *service.SessionContext {
	return &service.SessionContext{
		ClientIP:   ip.GetClientIP(c),
		UserAgent:  c.GetHeader("User-Agent"),
		APIKeyID:   apiKeyID,
		RealUserID: c.GetHeader("X-Real-User-Id"),
	}
}

func parseGatewayRequestWithSessionContext(c *gin.Context, apiKeyID int64, body []byte, requestType string, fallbackModel string, fallbackStream bool) *service.ParsedRequest {
	bodyRef := service.NewRequestBodyRef(body)
	parsedReq, _ := service.ParseGatewayRequest(bodyRef, requestType)
	if parsedReq == nil {
		parsedReq = &service.ParsedRequest{Model: fallbackModel, Stream: fallbackStream, Body: bodyRef}
	}
	parsedReq.SessionContext = newGatewaySessionContext(c, apiKeyID)
	return parsedReq
}
