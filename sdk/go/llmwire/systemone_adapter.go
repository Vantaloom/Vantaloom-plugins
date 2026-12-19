package llmwire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"sort"
	"strconv"
	"strings"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// BuildSystemOneAdapterRequest converts a `SystemOneEvalPayload` into a `CanonicalGenerateRequest`
// using constrained `json_schema` structured outputs (`TypeSafeEvaluation` bridge from `typesafe-ai/system-one-adapter-python`),
// enabling seamless fallback or side-by-side evaluation on OpenAI/Anthropic generative targets.
func BuildSystemOneAdapterRequest(model string, payload *mgv1.SystemOneEvalPayload) (*mgv1.CanonicalGenerateRequest, error) {
	if payload == nil || len(payload.GetQuestions()) == 0 {
		return nil, fmt.Errorf("systemone adapter: questions map is empty")
	}

	keys := make([]string, 0, len(payload.GetQuestions()))
	for k := range payload.GetQuestions() {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	answerProps := make(map[string]any, len(keys))
	var questionDescs strings.Builder

	for _, qKey := range keys {
		q := payload.GetQuestions()[qKey]
		if q == nil {
			continue
		}
		switch q.GetType() {
		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_NOUL:
			answerProps[qKey] = map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"noul": map[string]any{"type": "number"}},
				"required":             []string{"noul"},
				"additionalProperties": false,
			}
			fmt.Fprintf(&questionDescs, "- Question %q (noul probability in [0.0, 1.0]): instructions=%s criteria=%s\n",
				qKey, q.GetInstructionsJson(), q.GetCriteriaJson())

		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_CHOICE:
			var crit map[string]json.RawMessage
			if err := json.Unmarshal([]byte(q.GetCriteriaJson()), &crit); err != nil || len(crit) == 0 {
				return nil, fmt.Errorf("systemone adapter: choice question %q requires non-empty object criteria", qKey)
			}
			cKeys := make([]string, 0, len(crit))
			probProps := make(map[string]any, len(crit))
			for ck := range crit {
				cKeys = append(cKeys, ck)
				probProps[ck] = map[string]any{"type": "number"}
			}
			sort.Strings(cKeys)
			answerProps[qKey] = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"probabilities": map[string]any{
						"type":                 "object",
						"properties":           probProps,
						"required":             cKeys,
						"additionalProperties": false,
					},
				},
				"required":             []string{"probabilities"},
				"additionalProperties": false,
			}
			fmt.Fprintf(&questionDescs, "- Question %q (choice probabilities summing to 1.0 over %v): instructions=%s criteria=%s\n",
				qKey, cKeys, q.GetInstructionsJson(), q.GetCriteriaJson())

		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_SCORE:
			var levels []json.RawMessage
			if err := json.Unmarshal([]byte(q.GetCriteriaJson()), &levels); err != nil || len(levels) < 2 {
				return nil, fmt.Errorf("systemone adapter: score question %q requires 2..10 rubric levels", qKey)
			}
			lKeys := make([]string, 0, len(levels))
			probProps := make(map[string]any, len(levels))
			for idx := range levels {
				lk := strconv.Itoa(idx)
				lKeys = append(lKeys, lk)
				probProps[lk] = map[string]any{"type": "number"}
			}
			answerProps[qKey] = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"probabilities": map[string]any{
						"type":                 "object",
						"properties":           probProps,
						"required":             lKeys,
						"additionalProperties": false,
					},
				},
				"required":             []string{"probabilities"},
				"additionalProperties": false,
			}
			fmt.Fprintf(&questionDescs, "- Question %q (ordinal score probabilities summing to 1.0 over levels 0..%d): instructions=%s criteria=%s\n",
				qKey, len(levels)-1, q.GetInstructionsJson(), q.GetCriteriaJson())

		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_BOX:
			answerProps[qKey] = map[string]any{
				"type": "object",
				"properties": map[string]any{
					"top":        map[string]any{"type": "number"},
					"bottom":     map[string]any{"type": "number"},
					"left":       map[string]any{"type": "number"},
					"right":      map[string]any{"type": "number"},
					"confidence": map[string]any{"type": "number"},
				},
				"required":             []string{"top", "bottom", "left", "right", "confidence"},
				"additionalProperties": false,
			}
			fmt.Fprintf(&questionDescs, "- Question %q (normalized bounding box fractions in [0.0, 1.0]): instructions=%s\n",
				qKey, q.GetInstructionsJson())
		}
	}

	schemaObj := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"answers": map[string]any{
				"type":                 "object",
				"properties":           answerProps,
				"required":             keys,
				"additionalProperties": false,
			},
		},
		"required":             []string{"answers"},
		"additionalProperties": false,
	}
	schemaBytes, _ := json.Marshal(schemaObj)

	var userBlocks []*mgv1.CanonicalContentBlock
	for aKey, asset := range payload.GetAssets() {
		if asset == nil {
			continue
		}
		mt := "image/png"
		if strings.EqualFold(asset.GetFormat(), "jpg") || strings.EqualFold(asset.GetFormat(), "jpeg") {
			mt = "image/jpeg"
		}
		userBlocks = append(userBlocks,
			&mgv1.CanonicalContentBlock{
				Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
				Text: fmt.Sprintf("[Asset %q]:", aKey),
			},
			&mgv1.CanonicalContentBlock{
				Kind:       mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_IMAGE,
				MediaType:  mt,
				MediaBytes: asset.GetData(),
				MediaUrl:   asset.GetDataBase64(),
			},
		)
	}
	userBlocks = append(userBlocks, &mgv1.CanonicalContentBlock{
		Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
		Text: fmt.Sprintf("Evaluate the following state against every question and output calibrated probabilities in JSON.\n\n<state>\n%s\n</state>\n\n<questions>\n%s</questions>",
			payload.GetStateJson(), questionDescs.String()),
	})

	strictTrue := true
	return &mgv1.CanonicalGenerateRequest{
		Model: model,
		System: []*mgv1.CanonicalContentBlock{
			{
				Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
				Text: "You are TypeSafe SystemOne Adapter, a calibrated probabilistic decision engine. Return strictly calibrated probabilities in [0,1] matching the JSON schema.",
			},
		},
		Messages: []*mgv1.CanonicalMessage{
			{
				Role:   mgv1.CanonicalRole_CANONICAL_ROLE_USER,
				Blocks: userBlocks,
			},
		},
		MaxOutputTokens:      4096,
		ResponseFormatType:   "json_schema",
		ResponseSchemaName:   "TypeSafeEvaluation",
		ResponseSchemaStrict: &strictTrue,
		ResponseJsonSchema:   string(schemaBytes),
	}, nil
}

// ParseSystemOneAdapterOutput converts raw structured JSON emitted by a generative LLM into calibrated
// `SystemOneAnswer` records using the exact entropy/variance confidence metrics from `system-one-adapter-python`.
func ParseSystemOneAdapterOutput(rawJSON string, payload *mgv1.SystemOneEvalPayload) (map[string]*mgv1.SystemOneAnswer, error) {
	var env struct {
		Answers map[string]json.RawMessage `json:"answers"`
	}
	trimmed := strings.TrimSpace(rawJSON)
	if err := json.Unmarshal([]byte(trimmed), &env); err != nil || len(env.Answers) == 0 {
		return nil, fmt.Errorf("systemone adapter: invalid JSON output: %s", trimmed)
	}

	out := make(map[string]*mgv1.SystemOneAnswer, len(payload.GetQuestions()))
	for qKey, q := range payload.GetQuestions() {
		rawAns, ok := env.Answers[qKey]
		if !ok {
			return nil, fmt.Errorf("systemone adapter: missing answer for %q", qKey)
		}
		switch q.GetType() {
		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_NOUL:
			var item struct {
				Noul float64 `json:"noul"`
			}
			if err := json.Unmarshal(rawAns, &item); err != nil {
				return nil, err
			}
			out[qKey] = &mgv1.SystemOneAnswer{
				Type: mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_NOUL,
				Noul: clamp01(item.Noul),
			}

		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_CHOICE:
			var item struct {
				Probabilities map[string]float64 `json:"probabilities"`
			}
			if err := json.Unmarshal(rawAns, &item); err != nil || len(item.Probabilities) == 0 {
				return nil, fmt.Errorf("systemone adapter: invalid choice probabilities for %q", qKey)
			}
			probs := normalizeProbabilities(item.Probabilities)
			bestKey := ""
			bestP := -1.0
			for k, p := range probs {
				if p > bestP || (p == bestP && (bestKey == "" || k < bestKey)) {
					bestP = p
					bestKey = k
				}
			}
			conf := choiceEntropyConfidence(probs)
			out[qKey] = &mgv1.SystemOneAnswer{
				Type:          mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_CHOICE,
				Choice:        bestKey,
				Confidence:    &conf,
				Probabilities: probs,
			}

		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_SCORE:
			var item struct {
				Probabilities map[string]float64 `json:"probabilities"`
			}
			if err := json.Unmarshal(rawAns, &item); err != nil || len(item.Probabilities) < 2 {
				return nil, fmt.Errorf("systemone adapter: invalid score probabilities for %q", qKey)
			}
			probs := normalizeProbabilities(item.Probabilities)
			var levels []json.RawMessage
			_ = json.Unmarshal([]byte(q.GetCriteriaJson()), &levels)
			legend := make(map[string]json.RawMessage, len(levels))
			for i, lv := range levels {
				legend[strconv.Itoa(i)] = lv
			}
			legendBytes, _ := json.Marshal(legend)

			expected := 0.0
			for idx := 0; idx < len(probs); idx++ {
				expected += float64(idx) * probs[strconv.Itoa(idx)]
			}
			conf := scoreVarianceConfidence(probs, expected)
			out[qKey] = &mgv1.SystemOneAnswer{
				Type:          mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_SCORE,
				Score:         expected,
				Confidence:    &conf,
				Probabilities: probs,
				LegendJson:    string(legendBytes),
			}

		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_BOX:
			var item struct {
				Top        float64 `json:"top"`
				Bottom     float64 `json:"bottom"`
				Left       float64 `json:"left"`
				Right      float64 `json:"right"`
				Confidence float64 `json:"confidence"`
			}
			if err := json.Unmarshal(rawAns, &item); err != nil {
				return nil, err
			}
			conf := clamp01(item.Confidence)
			out[qKey] = &mgv1.SystemOneAnswer{
				Type:       mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_BOX,
				Confidence: &conf,
				Box: &mgv1.SystemOneBox{
					Top:    clamp01(item.Top),
					Bottom: clamp01(item.Bottom),
					Left:   clamp01(item.Left),
					Right:  clamp01(item.Right),
				},
			}
		}
	}
	return out, nil
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func normalizeProbabilities(in map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(in))
	sum := 0.0
	for k, v := range in {
		c := v
		if math.IsNaN(c) || math.IsInf(c, 0) || c < 0 {
			c = 0
		}
		out[k] = c
		sum += c
	}
	if sum <= 0 {
		u := 1.0 / float64(max(1, len(out)))
		for k := range out {
			out[k] = u
		}
		return out
	}
	for k, v := range out {
		out[k] = v / sum
	}
	return out
}

func choiceEntropyConfidence(probs map[string]float64) float64 {
	k := len(probs)
	if k <= 1 {
		return 1.0
	}
	entropy := 0.0
	for _, p := range probs {
		if p > 0 {
			entropy -= p * math.Log(p)
		}
	}
	maxEntropy := math.Log(float64(k))
	if maxEntropy <= 0 {
		return 1.0
	}
	return clamp01(1.0 - entropy/maxEntropy)
}

func scoreVarianceConfidence(probs map[string]float64, mean float64) float64 {
	k := len(probs)
	if k <= 1 {
		return 1.0
	}
	variance := 0.0
	for idx := 0; idx < k; idx++ {
		p := probs[strconv.Itoa(idx)]
		diff := float64(idx) - mean
		variance += p * diff * diff
	}
	halfSpan := float64(k-1) / 2.0
	maxVar := halfSpan * halfSpan
	if maxVar <= 0 {
		return 1.0
	}
	return clamp01(1.0 - variance/maxVar)
}

func wireStringToSystemOneType(s string) (mgv1.SystemOneQuestionType, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "noul":
		return mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_NOUL, true
	case "choice":
		return mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_CHOICE, true
	case "score":
		return mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_SCORE, true
	case "box":
		return mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_BOX, true
	default:
		return mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_UNSPECIFIED, false
	}
}

// ParseInboundSystemOneHTTP parses an inbound `POST /v1/systemone` HTTP payload
// (supporting both `application/json` and RFC 7578 `multipart/form-data` + `Content-Encoding: zstd`).
func ParseInboundSystemOneHTTP(contentType string, contentEncoding string, headers map[string]string, rawBody []byte) (*mgv1.SystemOneEvalPayload, error) {
	body := rawBody
	if strings.EqualFold(strings.TrimSpace(contentEncoding), "zstd") {
		dec, err := DecompressZstd(rawBody, 64<<20)
		if err != nil {
			return nil, fmt.Errorf("failed decompressing zstd SystemOne request: %w", err)
		}
		body = dec
	}

	mediaType, params, _ := mime.ParseMediaType(contentType)
	var jsonPart []byte
	binaryParts := make(map[string][]byte)
	preferMultipart := false

	if strings.EqualFold(mediaType, "multipart/form-data") && params["boundary"] != "" {
		preferMultipart = true
		mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, err
			}
			data, _ := io.ReadAll(io.LimitReader(part, 32<<20))
			if part.FormName() == "request" {
				jsonPart = data
			} else if part.FormName() != "" {
				binaryParts[part.FormName()] = data
			}
		}
	} else {
		jsonPart = body
	}

	var parsed struct {
		Model     string                     `json:"model"`
		State     json.RawMessage            `json:"state"`
		Questions map[string]json.RawMessage `json:"questions"`
		Assets    map[string]struct {
			Type       string `json:"type"`
			Format     string `json:"format"`
			DataBase64 string `json:"data_base64"`
			Part       string `json:"part"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(jsonPart, &parsed); err != nil {
		return nil, err
	}

	out := &mgv1.SystemOneEvalPayload{
		Model:           parsed.Model,
		StateJson:       string(parsed.State),
		Questions:       make(map[string]*mgv1.SystemOneQuestion, len(parsed.Questions)),
		Assets:          make(map[string]*mgv1.SystemOneAsset, len(parsed.Assets)),
		PreferMultipart: preferMultipart,
		LongContext:     strings.EqualFold(headers["typesafe-danger-zone-long-context"], "true"),
		AllowImages:     strings.EqualFold(headers["typesafe-danger-zone-images"], "true"),
	}

	for qk, rawQ := range parsed.Questions {
		var q struct {
			Type         string          `json:"type"`
			Instructions json.RawMessage `json:"instructions"`
			Criteria     json.RawMessage `json:"criteria"`
		}
		if err := json.Unmarshal(rawQ, &q); err != nil {
			return nil, err
		}
		qt, ok := wireStringToSystemOneType(q.Type)
		if !ok {
			return nil, fmt.Errorf("unknown SystemOne question type %q", q.Type)
		}
		out.Questions[qk] = &mgv1.SystemOneQuestion{
			Type:             qt,
			InstructionsJson: string(q.Instructions),
			CriteriaJson:     string(q.Criteria),
		}
	}

	for ak, a := range parsed.Assets {
		asset := &mgv1.SystemOneAsset{
			Type:       a.Type,
			Format:     a.Format,
			DataBase64: a.DataBase64,
		}
		if a.Part != "" {
			if bin, ok := binaryParts[a.Part]; ok {
				asset.Data = bin
			}
		}
		out.Assets[ak] = asset
	}
	return out, nil
}

// EncodeSystemOneHTTPResponse serializes an `EvaluateSystemOneResponse` back to the official TypeSafe `/v1/systemone` wire JSON.
func EncodeSystemOneHTTPResponse(resp *mgv1.EvaluateSystemOneResponse) ([]byte, error) {
	ansWire := make(map[string]any, len(resp.GetAnswers()))
	for k, a := range resp.GetAnswers() {
		if a == nil {
			continue
		}
		switch a.GetType() {
		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_NOUL:
			ansWire[k] = map[string]any{
				"type": "noul",
				"noul": a.GetNoul(),
			}
		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_CHOICE:
			m := map[string]any{
				"type":          "choice",
				"choice":        a.GetChoice(),
				"probabilities": a.GetProbabilities(),
			}
			if a.Confidence != nil {
				m["confidence"] = a.GetConfidence()
			}
			ansWire[k] = m
		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_SCORE:
			m := map[string]any{
				"type":          "score",
				"score":         a.GetScore(),
				"probabilities": a.GetProbabilities(),
			}
			if a.Confidence != nil {
				m["confidence"] = a.GetConfidence()
			}
			if lg := strings.TrimSpace(a.GetLegendJson()); lg != "" && json.Valid([]byte(lg)) {
				m["legend"] = json.RawMessage(lg)
			}
			ansWire[k] = m
		case mgv1.SystemOneQuestionType_SYSTEM_ONE_QUESTION_TYPE_BOX:
			bx := a.GetBox()
			boxMap := map[string]float64{}
			if bx != nil {
				boxMap["top"] = bx.GetTop()
				boxMap["bottom"] = bx.GetBottom()
				boxMap["left"] = bx.GetLeft()
				boxMap["right"] = bx.GetRight()
			}
			m := map[string]any{
				"type": "box",
				"box":  boxMap,
			}
			if a.Confidence != nil {
				m["confidence"] = a.GetConfidence()
			}
			ansWire[k] = m
		}
	}

	var inTok, outTok uint64
	if u := resp.GetUsage(); u != nil {
		inTok = u.GetInputTokens()
		outTok = u.GetOutputTokens()
	}
	return json.Marshal(map[string]any{
		"model":   resp.GetModel(),
		"answers": ansWire,
		"usage": map[string]any{
			"input_tokens":  inTok,
			"output_tokens": outTok,
		},
	})
}
