package sms

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/big"
	"strings"
	"time"
)

const (
	// CaptchaTTL 为防人机图形验证码有效时长（3 分钟）。
	CaptchaTTL = 3 * time.Minute
	// CaptchaIPMinuteLimit 为单 IP 每分钟最多获取图形验证码次数。
	CaptchaIPMinuteLimit = 30
	// CaptchaLength 为图形验证码字符数。
	CaptchaLength = 4
	captchaWidth  = 180
	captchaHeight = 56
)

var (
	ErrCaptchaRequired    = errors.New("请先完成人机安全验证")
	ErrCaptchaInvalid     = errors.New("图形验证码错误或已过期，请刷新重试")
	ErrCaptchaRateLimited = errors.New("获取图形验证码过于频繁，请稍后再试")
)

// CaptchaChallenge 描述发放给前端弹窗的图形人机验证挑战。
type CaptchaChallenge struct {
	CaptchaID    string `json:"captcha_id"`
	ImageDataURL string `json:"image_data_url"`
	ExpiresIn    int    `json:"expires_in"`
}

func (s *Service) checkAndIncrCaptchaIPRate(ctx context.Context, clientIP string) bool {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		return true
	}
	return s.incrAndCheckLimit(ctx, "opc:sms:captcha:ip:"+ip, time.Minute, CaptchaIPMinuteLimit)
}

func randIntn(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

// GenerateCaptcha 生成 4 位去混淆 PNG 图形验证码，并按 IP 做每分钟 30 次频控。
func (s *Service) GenerateCaptcha(ctx context.Context, clientIP string) (*CaptchaChallenge, error) {
	if !s.checkAndIncrCaptchaIPRate(ctx, clientIP) {
		return nil, ErrCaptchaRateLimited
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.Grow(CaptchaLength)
	for i := 0; i < CaptchaLength; i++ {
		sb.WriteByte(captchaAlphabet[randIntn(len(captchaAlphabet))])
	}
	answer := sb.String()
	dataURL, err := renderCaptchaPNG(answer)
	if err != nil {
		return nil, err
	}
	captchaID := hex.EncodeToString(idBytes)
	s.setKey(ctx, "opc:sms:captcha:"+captchaID, answer, CaptchaTTL)
	return &CaptchaChallenge{
		CaptchaID:    captchaID,
		ImageDataURL: dataURL,
		ExpiresIn:    int(CaptchaTTL.Seconds()),
	}, nil
}

// VerifyAndConsumeCaptcha 校验图形验证码并无论对错立即单次销毁。
func (s *Service) VerifyAndConsumeCaptcha(ctx context.Context, captchaID, inputCode string) error {
	id := strings.TrimSpace(captchaID)
	code := strings.ToUpper(strings.TrimSpace(inputCode))
	if id == "" || code == "" {
		return ErrCaptchaRequired
	}
	key := "opc:sms:captcha:" + id
	expected, ok := s.getKey(ctx, key)
	if !ok {
		return ErrCaptchaInvalid
	}
	s.delKey(ctx, key)
	expectedUpper := strings.ToUpper(strings.TrimSpace(expected))
	if len(code) != len(expectedUpper) || subtle.ConstantTimeCompare([]byte(expectedUpper), []byte(code)) != 1 {
		return ErrCaptchaInvalid
	}
	return nil
}

// IssueCaptchaForTest 写入指定答案的图形验证码挑战（仅供单元测试使用）。
func (s *Service) IssueCaptchaForTest(ctx context.Context, captchaID, answer string) {
	s.setKey(ctx, "opc:sms:captcha:"+strings.TrimSpace(captchaID), strings.ToUpper(strings.TrimSpace(answer)), CaptchaTTL)
}

func renderCaptchaPNG(answer string) (string, error) {
	img := image.NewRGBA(image.Rect(0, 0, captchaWidth, captchaHeight))
	for y := 0; y < captchaHeight; y++ {
		for x := 0; x < captchaWidth; x++ {
			r := uint8(236 + (x*10)/captchaWidth - (y*6)/captchaHeight)
			g := uint8(240 + (y*8)/captchaHeight)
			b := uint8(252 - (x*4)/captchaWidth)
			if x%18 == 0 && y%18 == 0 {
				r, g, b = 218, 224, 245
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	for i := 0; i < 3; i++ {
		baseY := 14.0 + float64(randIntn(captchaHeight-28))
		amp := 4.0 + float64(randIntn(5))
		freq := 0.04 + float64(randIntn(4))*0.012
		phase := float64(randIntn(628)) / 100.0
		lc := color.RGBA{R: uint8(130 + randIntn(50)), G: uint8(138 + randIntn(50)), B: uint8(205 + randIntn(35)), A: 255}
		for x := 0; x < captchaWidth; x++ {
			cy := int(math.Round(baseY + amp*math.Sin(float64(x)*freq+phase)))
			for dy := 0; dy <= 1; dy++ {
				if cy+dy >= 0 && cy+dy < captchaHeight {
					img.SetRGBA(x, cy+dy, lc)
				}
			}
		}
	}
	for i := 0; i < 28; i++ {
		img.SetRGBA(randIntn(captchaWidth), randIntn(captchaHeight), color.RGBA{
			R: uint8(105 + randIntn(70)), G: uint8(115 + randIntn(70)), B: uint8(190 + randIntn(45)), A: 255,
		})
	}
	palette := []color.RGBA{
		{R: 55, G: 48, B: 163, A: 255},
		{R: 30, G: 64, B: 175, A: 255},
		{R: 109, G: 40, B: 217, A: 255},
		{R: 15, G: 118, B: 110, A: 255},
	}
	for idx, ch := range answer {
		glyph, ok := captchaGlyphs[ch]
		if !ok {
			continue
		}
		cx := 28.0 + float64(idx)*40.0 + float64(randIntn(5)-2)
		cy := float64(captchaHeight)/2.0 + float64(randIntn(9)-4)
		angle := float64(randIntn(29)-14) * math.Pi / 180.0
		cosA, sinA := math.Cos(angle), math.Sin(angle)
		col := palette[randIntn(len(palette))]
		for dy := -18; dy <= 18; dy++ {
			for dx := -15; dx <= 15; dx++ {
				ux := float64(dx)*cosA + float64(dy)*sinA
				uy := -float64(dx)*sinA + float64(dy)*cosA
				gx := int(math.Floor(ux/4.0 + 2.5))
				gy := int(math.Floor(uy/4.0 + 3.5))
				if gx >= 0 && gx < 5 && gy >= 0 && gy < 7 && (glyph[gy]>>(4-gx))&1 == 1 {
					px, py := int(math.Round(cx))+dx, int(math.Round(cy))+dy
					if px >= 0 && px < captchaWidth && py >= 0 && py < captchaHeight {
						img.SetRGBA(px, py, col)
					}
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
