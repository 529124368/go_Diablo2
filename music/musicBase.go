package music

import (
	"bytes"
	"embed"
	"game/tools"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

var cont *audio.Context
var musicRate int = 44100

type scenceMusic struct {
	cont *audio.Player
	name string
}
type MusicBGM struct {
	asset                *embed.FS
	AudioMusicScencePool []scenceMusic //场景音乐池
	AudioContBGM         *audio.Player
	BgmMusicName         string
	mu                   sync.Mutex // 保护音乐池与播放器的并发访问
}

func NewMusicBGM(images *embed.FS) *MusicBGM {
	cont = audio.NewContext(musicRate)
	m := &MusicBGM{
		asset:                images,
		AudioMusicScencePool: make([]scenceMusic, 0),
		AudioContBGM:         nil,
		BgmMusicName:         "",
	}
	return m
}

//播放背景音乐
func (m *MusicBGM) PlayBGMusic(name string, ty int) {
	go func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if name != m.BgmMusicName {
			if m.AudioContBGM != nil {
				m.AudioContBGM.Close()
				m.AudioContBGM = nil
			}
			var ss *audio.Player
			switch ty {
			case tools.MUSICMP3:
				s := m.LoadMp3(name)
				if s == nil {
					return
				}
				ss, _ = cont.NewPlayer(s)
			case tools.MUSICWAV:
				s := m.LoadWav(name)
				if s == nil {
					return
				}
				ss, _ = cont.NewPlayer(s)
			}
			if ss == nil {
				return
			}
			m.AudioContBGM = ss
			m.BgmMusicName = name
			ss.Play()
		} else if m.AudioContBGM != nil {
			m.AudioContBGM.Rewind()
			m.AudioContBGM.Play()
		}
	}()
}

//播放场景音乐
func (m *MusicBGM) PlayMusic(name string, ty int) {
	go func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.checkIsScenceMusicAtPlay(name) {
			return
		}
		//判断是否加载过此音乐
		if j := m.getPool(name); j != nil {
			j.Rewind()
			j.Play()
			return
		}
		var n *audio.Player
		switch ty {
		case tools.MUSICMP3:
			ss := m.LoadMp3(name)
			if ss == nil {
				return
			}
			n, _ = cont.NewPlayer(ss)
		case tools.MUSICWAV:
			ss := m.LoadWav(name)
			if ss == nil {
				return
			}
			n, _ = cont.NewPlayer(ss)
		}
		if n == nil {
			return
		}
		n.Play()
		m.pushPool(name, n)
	}()
}

func (m *MusicBGM) pushPool(name string, a *audio.Player) {
	var s scenceMusic
	s.name = name
	s.cont = a
	m.AudioMusicScencePool = append(m.AudioMusicScencePool, s)
}

func (m *MusicBGM) getPool(name string) *audio.Player {
	for _, v := range m.AudioMusicScencePool {
		if name == v.name {
			return v.cont
		}
	}
	return nil
}
func (m *MusicBGM) checkIsScenceMusicAtPlay(name string) bool {
	alive := m.AudioMusicScencePool[:0]
	playing := false
	for _, v := range m.AudioMusicScencePool {
		if v.cont == nil {
			continue
		}
		if v.name != name && v.cont.IsPlaying() {
			v.cont.Close()
			continue // 已关闭的播放器移出池，避免下次复用到失效实例
		}
		alive = append(alive, v)
		if v.name == name && v.cont.IsPlaying() {
			playing = true
		}
	}
	m.AudioMusicScencePool = alive
	return playing
}

//MP3
func (m *MusicBGM) LoadMp3(name string) *mp3.Stream {
	bgm, err := m.asset.ReadFile("resource/BGM/" + name)
	if err != nil {
		return nil
	}
	ss, err := mp3.DecodeWithSampleRate(musicRate, bytes.NewReader(bgm))
	if err != nil {
		return nil
	}
	return ss
}

//Wav
func (m *MusicBGM) LoadWav(name string) *wav.Stream {
	bgm, err := m.asset.ReadFile("resource/BGM/" + name)
	if err != nil {
		return nil
	}
	ss, err := wav.DecodeWithSampleRate(musicRate, bytes.NewReader(bgm))
	if err != nil {
		return nil
	}
	return ss
}

//关闭音乐
func (m *MusicBGM) CloseBGMusic() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.AudioContBGM != nil {
		m.AudioContBGM.Close()
		m.AudioContBGM = nil
	}
	m.BgmMusicName = ""
}

//停止音乐
func (m *MusicBGM) PauseBGMusic() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.AudioContBGM != nil {
		m.AudioContBGM.Pause()
	}
}

func (m *MusicBGM) IsPlayingBGMusic() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.AudioContBGM != nil && m.AudioContBGM.IsPlaying()
}
