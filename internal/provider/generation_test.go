package provider

import "testing"

func TestGenerationParams(t *testing.T) {
	for _, protocol := range []string{Responses, Chat, Messages, Gemini} {
		r := Route{Protocol: protocol, Reasoning: "high", MaxOutput: 900}
		_, b := request(r, "m", "s", "u", false, false)
		var value any
		switch protocol {
		case Responses:
			value = b["reasoning"].(obj)["effort"]
		case Chat:
			value = b["reasoning_effort"]
		case Messages:
			value = b["output_config"].(obj)["effort"]
		case Gemini:
			value = b["generationConfig"].(obj)["thinkingConfig"].(obj)["thinkingLevel"]
		}
		if value != "high" && value != "HIGH" {
			t.Fatalf("%s: %v", protocol, b)
		}
		r.Reasoning, r.Temperature = "", "0"
		_, b = request(r, "m", "s", "u", false, false)
		if protocol == Gemini {
			b = b["generationConfig"].(obj)
		}
		if b["temperature"] != float64(0) {
			t.Fatal(protocol, b)
		}
	}
	for _, temp := range []string{"NaN", "Inf", "-1", "1.1"} {
		r := ConfiguredAgent{ProviderID: "ollama", Route: Route{Temperature: temp}}
		if r.Connection().Validate() == nil {
			t.Error(temp)
		}
	}
}
