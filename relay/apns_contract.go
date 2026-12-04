package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The client uses the gateway's status to retire dead tokens, not the relay's 502.
type apnsFailure struct {
	Status int
	Detail string
}

func (e *apnsFailure) Error() string { return fmt.Sprintf("apns status %d %s", e.Status, e.Detail) }

func (a *apnsPusher) endpoint(env string) string {
	// Keep explicitly injected gateway URLs for tests/self-hosted transports.
	if a.baseURL != apnsProd && a.baseURL != apnsSandbox {
		return a.baseURL
	}
	if env == "" {
		return a.baseURL
	}
	if env == "sandbox" {
		return apnsSandbox
	}
	return apnsProd
}

func apnsRequest(req pushRequest, jwt, topic string, now int64) (map[string]any, map[string]string) {
	headers := map[string]string{"authorization": "bearer " + jwt, "apns-topic": topic, "apns-push-type": "alert", "content-type": "application/json"}
	if req.LiveActivity {
		event := "update"
		if req.Event != nil && strings.TrimSpace(*req.Event) != "" {
			event = strings.TrimSpace(*req.Event)
		}
		ts := now
		if req.Timestamp > 0 {
			ts = req.Timestamp
		}
		content := req.ContentState
		if content == nil {
			content = map[string]any{}
		}
		aps := map[string]any{"timestamp": ts, "event": event, "content-state": content}
		if req.StaleDate > 0 {
			aps["stale-date"] = req.StaleDate
		}
		if req.DismissalDate > 0 {
			aps["dismissal-date"] = req.DismissalDate
		}
		if req.RelevanceScore != nil && !math.IsNaN(*req.RelevanceScore) && !math.IsInf(*req.RelevanceScore, 0) && *req.RelevanceScore >= 0 && *req.RelevanceScore <= 100 {
			aps["relevance-score"] = *req.RelevanceScore
		}
		if event == "start" {
			if req.AttributesType != "" {
				aps["attributes-type"] = req.AttributesType
			}
			if len(req.Attributes) > 0 {
				aps["attributes"] = req.Attributes
			}
			if len(req.Alert) > 0 {
				aps["alert"] = req.Alert
			}
		}
		headers["apns-topic"] = topic + ".push-type.liveactivity"
		headers["apns-push-type"] = "liveactivity"
		if req.Priority == 5 {
			headers["apns-priority"] = "5"
		} else {
			headers["apns-priority"] = "10"
		}
		return map[string]any{"aps": aps}, headers
	}
	if req.Silent {
		headers["apns-push-type"] = "background"
		headers["apns-priority"] = "5"
	}
	if req.CollapseID != "" {
		headers["apns-collapse-id"] = req.CollapseID
	}
	if req.Expiration > 0 {
		headers["apns-expiration"] = strconv.FormatInt(req.Expiration, 10)
	}
	return apnsPayload(req), headers
}
