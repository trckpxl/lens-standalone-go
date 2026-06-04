package client

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"time"

	"github.com/trckpxl/lens-standalone-go/image"
	"github.com/trckpxl/lens-standalone-go/proto"
)

const (
	LensCruploadEndpoint = "https://lensfrontend-pa.googleapis.com/v1/crupload"
	DefaultAPIKey        = "AIzaSyDr2UxVnv_U85AbhhY8XSHSIavUW0DC-sY"
	DefaultUserAgent     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
)

type LensResult struct {
	FullText    string
	Paragraphs  []Paragraph
	Translation *string
}

type Paragraph struct {
	Text     string
	Lines    []Line
	Geometry *GeometryData
}

type Line struct {
	Text     string
	Words    []Word
	Geometry *GeometryData
}

type Word struct {
	Text      string
	Separator string
	Geometry  *GeometryData
}

type GeometryData struct {
	CenterX   float32
	CenterY   float32
	Width     float32
	Height    float32
	RotationZ float32
	AngleDeg  float32
}

type LensClient struct {
	client *http.Client
	apiKey string
}

func NewLensClient(apiKey string) *LensClient {
	if apiKey == "" {
		apiKey = DefaultAPIKey
	}
	return &LensClient{
		client: &http.Client{Timeout: 60 * time.Second},
		apiKey: apiKey,
	}
}

func NewLensClientWithProxy(apiKey string, proxyURL string) (*LensClient, error) {
	if apiKey == "" {
		apiKey = DefaultAPIKey
	}

	transport := &http.Transport{}
	if proxyURL != "" {
		parsedProxy, err := url.Parse(proxyURL)
		if err != nil {
			return nil, fmt.Errorf("failed to parse proxy URL '%s': %w", proxyURL, err)
		}
		transport.Proxy = http.ProxyURL(parsedProxy)
	}

	return &LensClient{
		client: &http.Client{
			Timeout:   60 * time.Second,
			Transport: transport,
		},
		apiKey: apiKey,
	}, nil
}

func (c *LensClient) ProcessImagePath(path string, lang string) (*LensResult, error) {
	processed, err := image.ProcessImageFromPath(path)
	if err != nil {
		return nil, err
	}
	return c.sendRequest(processed, lang)
}

func (c *LensClient) ProcessImageBytes(imgBytes []byte, lang string) (*LensResult, error) {
	processed, err := image.ProcessImageFromBytes(imgBytes)
	if err != nil {
		return nil, err
	}
	return c.sendRequest(processed, lang)
}

func (c *LensClient) sendRequest(processed *image.ProcessedImage, lang string) (*LensResult, error) {
	if lang == "" {
		lang = "en"
	}

	payloadBytes := buildRequest(processed.Bytes, processed.Width, processed.Height, lang)

	req, err := http.NewRequest("POST", LensCruploadEndpoint, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("X-Goog-Api-Key", c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API Error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	return c.parseResponse(respBytes)
}

func buildRequest(imageBytes []byte, width, height int32, lang string) []byte {
	locale := proto.NewBuffer()
	locale.WriteStringField(1, lang)
	locale.WriteStringField(2, "US")
	locale.WriteStringField(3, "America/New_York")

	client := proto.NewBuffer()
	client.WriteInt32Field(1, 3) // Platform: Web (3)
	client.WriteInt32Field(2, 4) // Surface: Chromium (4)
	client.WriteMessageField(4, locale)

	// Local source of randomness for UUID
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	uuidVal := r.Uint64()

	reqID := proto.NewBuffer()
	reqID.WriteUint64Field(1, uuidVal)
	reqID.WriteInt32Field(2, 1)
	reqID.WriteInt32Field(3, 1)

	reqContext := proto.NewBuffer()
	reqContext.WriteMessageField(3, reqID)
	reqContext.WriteMessageField(4, client)

	imgPayload := proto.NewBuffer()
	imgPayload.WriteBytesField(1, imageBytes)

	imgMeta := proto.NewBuffer()
	imgMeta.WriteInt32Field(1, width)
	imgMeta.WriteInt32Field(2, height)

	imgData := proto.NewBuffer()
	imgData.WriteMessageField(1, imgPayload)
	imgData.WriteMessageField(3, imgMeta)

	objReq := proto.NewBuffer()
	objReq.WriteMessageField(1, reqContext)
	objReq.WriteMessageField(3, imgData)

	srvReq := proto.NewBuffer()
	srvReq.WriteMessageField(1, objReq)

	return srvReq.Bytes()
}

func (c *LensClient) parseResponse(data []byte) (*LensResult, error) {
	fields, err := proto.ParseProto(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse root response proto: %w", err)
	}

	objResList := fields[2]
	if len(objResList) == 0 {
		return &LensResult{}, nil
	}

	objResFields, err := proto.ParseProto(objResList[0].Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse objects_response proto: %w", err)
	}

	var paragraphsList []Paragraph
	var fullTextBuffer bytes.Buffer

	// Extract Text (OCR Data)
	if len(objResFields[3]) > 0 {
		textFields, err := proto.ParseProto(objResFields[3][0].Bytes)
		if err == nil && len(textFields[1]) > 0 {
			layoutFields, err := proto.ParseProto(textFields[1][0].Bytes)
			if err == nil {
				// paragraphs is repeated tag 1 inside TextLayout
				for _, paraField := range layoutFields[1] {
					para, text := parseParagraph(paraField.Bytes)
					if text != "" {
						fullTextBuffer.WriteString(text)
						fullTextBuffer.WriteByte('\n')
						paragraphsList = append(paragraphsList, para)
					}
				}
			}
		}
	}

	// Extract Translation (Deep Gleams Data)
	var translation *string
	var translations []string

	// deep_gleams is repeated tag 4
	for _, gleamField := range objResFields[4] {
		gleamFields, err := proto.ParseProto(gleamField.Bytes)
		if err == nil && len(gleamFields[10]) > 0 {
			// translation is tag 10
			transFields, err := proto.ParseProto(gleamFields[10][0].Bytes)
			if err == nil {
				// status is tag 1, translation string is tag 4
				statusSuccess := false
				if len(transFields[1]) > 0 {
					statusFields, err := proto.ParseProto(transFields[1][0].Bytes)
					if err == nil && len(statusFields[1]) > 0 {
						if statusFields[1][0].Varint == 1 { // TranslationStatus::Success
							statusSuccess = true
						}
					}
				}
				if statusSuccess && len(transFields[4]) > 0 {
					transStr := string(transFields[4][0].Bytes)
					if transStr != "" {
						translations = append(translations, transStr)
					}
				}
			}
		}
	}

	if len(translations) > 0 {
		var trBuf bytes.Buffer
		for i, tr := range translations {
			if i > 0 {
				trBuf.WriteByte('\n')
			}
			trBuf.WriteString(tr)
		}
		s := trBuf.String()
		translation = &s
	}

	fullText := fullTextBuffer.String()
	if len(fullText) > 0 && fullText[len(fullText)-1] == '\n' {
		fullText = fullText[:len(fullText)-1]
	}

	return &LensResult{
		FullText:    fullText,
		Paragraphs:  paragraphsList,
		Translation: translation,
	}, nil
}

func parseParagraph(data []byte) (Paragraph, string) {
	fields, err := proto.ParseProto(data)
	if err != nil {
		return Paragraph{}, ""
	}

	var lines []Line
	var textParts []string

	// lines is repeated tag 2
	for _, lineField := range fields[2] {
		line, text := parseLine(lineField.Bytes)
		if text != "" {
			textParts = append(textParts, text)
			lines = append(lines, line)
		}
	}

	var fullParaText string
	if len(textParts) > 0 {
		var buf bytes.Buffer
		for i, part := range textParts {
			if i > 0 {
				buf.WriteByte('\n')
			}
			buf.WriteString(part)
		}
		fullParaText = buf.String()
	}

	var geometry *GeometryData
	if len(fields[3]) > 0 {
		geometry = parseGeometry(fields[3][0].Bytes)
	}

	return Paragraph{
		Text:     fullParaText,
		Lines:    lines,
		Geometry: geometry,
	}, fullParaText
}

func parseLine(data []byte) (Line, string) {
	fields, err := proto.ParseProto(data)
	if err != nil {
		return Line{}, ""
	}

	var words []Word
	var lineText bytes.Buffer

	// words is repeated tag 1
	for _, wordField := range fields[1] {
		wordFields, err := proto.ParseProto(wordField.Bytes)
		if err == nil {
			var plainText string
			var separator string
			if len(wordFields[2]) > 0 {
				plainText = string(wordFields[2][0].Bytes)
			}
			if len(wordFields[3]) > 0 {
				separator = string(wordFields[3][0].Bytes)
			}

			var geometry *GeometryData
			if len(wordFields[4]) > 0 {
				geometry = parseGeometry(wordFields[4][0].Bytes)
			}

			lineText.WriteString(plainText)
			lineText.WriteString(separator)

			words = append(words, Word{
				Text:      plainText,
				Separator: separator,
				Geometry:  geometry,
			})
		}
	}

	var geometry *GeometryData
	if len(fields[2]) > 0 {
		geometry = parseGeometry(fields[2][0].Bytes)
	}

	text := lineText.String()
	// trim trailing whitespace/separators if any
	return Line{
		Text:     text,
		Words:    words,
		Geometry: geometry,
	}, text
}

func parseGeometry(geomBytes []byte) *GeometryData {
	fields, err := proto.ParseProto(geomBytes)
	if err != nil || len(fields[1]) == 0 {
		return nil
	}
	bbFields, err := proto.ParseProto(fields[1][0].Bytes)
	if err != nil {
		return nil
	}

	var cx, cy, w, h, rot float32
	if len(bbFields[1]) > 0 {
		cx = bbFields[1][0].AsFloat32()
	}
	if len(bbFields[2]) > 0 {
		cy = bbFields[2][0].AsFloat32()
	}
	if len(bbFields[3]) > 0 {
		w = bbFields[3][0].AsFloat32()
	}
	if len(bbFields[4]) > 0 {
		h = bbFields[4][0].AsFloat32()
	}
	if len(bbFields[5]) > 0 {
		rot = bbFields[5][0].AsFloat32()
	}

	return &GeometryData{
		CenterX:   cx,
		CenterY:   cy,
		Width:     w,
		Height:    h,
		RotationZ: rot,
		AngleDeg:  rot * (180.0 / math.Pi),
	}
}
