package content

import (
	"fmt"
	"slices"
)

func (input fields) readBlockedUserAgents() ([]string, error) {
	robots, err := input.readTable("robots")
	if err != nil {
		return nil, err
	}
	robots.warnUnknown("blocked_user_agents")
	value, exists := robots.values["blocked_user_agents"]
	if !exists {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, robots.invalidField("blocked_user_agents", "must be an array of crawler names")
	}
	agents := make([]string, 0, len(items))
	for index, item := range items {
		name, ok := item.(string)
		if !ok || !validCrawlerName(name) {
			return nil, robots.invalidField(fmt.Sprintf("blocked_user_agents[%d]", index),
				"must be * or a crawler name containing only ASCII letters, hyphens, and underscores")
		}
		agents = append(agents, name)
	}
	if len(agents) > 1 && slices.Contains(agents, "*") {
		return nil, robots.invalidField("blocked_user_agents", "must not combine * with other entries")
	}
	return agents, nil
}

func validCrawlerName(name string) bool {
	if name == "*" {
		return true
	}
	if name == "" {
		return false
	}
	for _, character := range name {
		switch {
		case character >= 'A' && character <= 'Z', character >= 'a' && character <= 'z',
			character == '-', character == '_':
		default:
			return false
		}
	}
	return true
}
