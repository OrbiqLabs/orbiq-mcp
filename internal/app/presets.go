package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
)

type preset struct {
	id, name, lang, desc, file, text string
	tags                             []string
}

// Sample references published with the model bundle (samples/ref/*.wav).
var presets = []preset{
	{"v_preset_en", "Sunny", "English", "Young, bright and bursting with excitement.", "en_jett.wav",
		"Oh my gosh, you won't believe this — they called me back! I got the job! I've been waiting for this moment for months!",
		[]string{"excited", "young"}},
	{"v_preset_vi", "Bảo", "Vietnamese", "Kể chuyện cuốn, nhấn nhá nhanh và sống động.", "vi_male.wav",
		"Ở bộ lạc Hố Băng có một luật siêu dị! Muốn nhóm lửa là phải đốt đồ kỷ niệm rồi quên sạch nó. Ném món đồ quý vô than, lửa xanh vàng bùng lên ấm sực. Còn củi rừng đóng băng hả? Đánh đá kiểu gì cũng tắt ngúm!",
		[]string{"storytelling", "male", "energetic"}},
	{"v_preset_es", "Mateo", "Spanish", "Intense, hurt and angry; strong dramatic delivery.", "es_diego.wav",
		"¡No puedo creer que me hayas mentido otra vez! Confié en ti, ¿sabes? Y tú simplemente lo tiraste todo a la basura.",
		[]string{"dramatic", "angry"}},
	{"v_preset_zh", "Lan", "Chinese", "Hushed, suspenseful storyteller.", "zh_xinghe.wav",
		"你听，外面好像有脚步声……别出声，我们先躲在门后面，等它走远了再说。",
		[]string{"suspense", "whisper", "narration"}},
	{"v_preset_ja", "Hana", "Japanese", "Soft and gentle, joyful celebration.", "ja_yuu.wav",
		"やった！ついに完成したよ！みんなのおかげで、思っていたよりずっといい作品になったんだ！",
		[]string{"happy", "soft"}},
}

// ensurePresets imports the sample voices once (from a local bundle copy if present, else HF).
func (a *App) ensurePresets(ctx context.Context) error {
	c := a.Cfg.Get()
	marker := filepath.Join(a.Cfg.DataDir(), "voices", ".presets")
	if _, err := os.Stat(marker); err == nil {
		return nil
	}
	tmp := a.Cfg.Sub("tmp")
	for _, p := range presets {
		if _, err := a.Voices.Get(p.id); err == nil {
			continue
		}
		local := filepath.Join(a.Cfg.ModelDir(), "samples", "ref", p.file)
		raw, err := os.ReadFile(local)
		if err != nil {
			dst := filepath.Join(tmp, p.file)
			if err := engine.DownloadSample(ctx, c.ModelRepo, "samples/ref/"+p.file, dst); err != nil {
				return err
			}
			if raw, err = os.ReadFile(dst); err != nil {
				return err
			}
			_ = os.Remove(dst)
		}
		if _, err := a.ImportVoice(store.Voice{
			ID: p.id, Name: p.name, Language: p.lang, Description: p.desc,
			Tags: p.tags, RefText: p.text, Preset: true,
		}, raw); err != nil {
			return err
		}
	}
	return os.WriteFile(marker, []byte("1"), 0o644)
}
