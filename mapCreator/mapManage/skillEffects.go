package mapManage

import (
	"game/mapCreator/mapManage/monster"
	"game/skills"
	"game/status"
	"log"
	"math"
	"math/rand"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

// ---------- 技能特效系统 ----------
//
// 所有技能特效都用世界坐标保存，渲染时加上相机偏移。
// 发光部分使用 Kage 着色器（等离子球 / 扩散光环 / 圣光柱）配合 BlendLighter 叠加混合，
// 再叠加程序化闪电折线、火花粒子与地面冲击环，实现炫酷的魔法效果。
// 着色器延迟到第一次渲染时编译（需要图形上下文），失败时自动退回程序化发光绘制。

const (
	vfxSkyBolt     = iota // 天雷：从天空劈向目标点
	vfxChain              // 连锁闪电：沿 nodes 折线弹射
	vfxBurst              // 等离子爆炸球
	vfxRing               // 扩散光环
	vfxFrostNova          // 冰霜新星
	vfxBlinkOut           // 闪现离开
	vfxBlinkIn            // 闪现到达
	vfxHolyLight          // 圣光柱
	vfxShieldBurst        // 魔法盾展开
	vfxHitSpark           // 命中火花
)

const (
	projFireball = iota
	projMissile
)

// skillVfx 是一个短生命周期的技能视觉特效。
type skillVfx struct {
	kind      int
	x, y      float64
	age, ttl  int
	delay     int
	radius    float64
	r, g, b   float64
	size      float64
	progress0 float64 // 起始进度偏移（用于多重光环错开）
	nodes     []postion
	seed      float64
}

// skillProjectile 是飞行中的火球 / 奥术飞弹。
type skillProjectile struct {
	kind     int
	x, y     float64
	sx, sy   float64
	tx, ty   float64
	targetID int
	speed    float64
	age      int
	delay    int
	r, g, b  float64
	seed     float64
	fade     bool
}

// meteorStrike 是延迟落下的陨石。
type meteorStrike struct {
	x, y           float64
	age            int
	delay          int
	ttl            int
	radius         float64
	dmgMin, dmgMax int
	struck         bool
}

var plasmaShaderSrc = []byte(`//kage:unit pixels

package main

var Time float
var Color vec4
var Mode float
var Progress float

func Fragment(dstPos vec4, src0Pos vec2, color vec4) vec4 {
	// DrawRectShader 未提供源图时，src0Pos 即矩形内的像素坐标 (0..w, 0..h)，
	// imageSrc0Size() 返回矩形尺寸，二者相除得到与屏幕位置/缩放无关的 0..1 坐标。
	p := src0Pos / imageSrc0Size() * 2.0 - 1.0
	r := length(p)
	ang := atan2(p.y, p.x)
	t := Time
	n := sin(p.x*5.0 + t*2.1) * cos(p.y*5.0 - t*1.7)
	n += 0.5 * sin((p.x*0.7 + p.y)*7.0 + t*2.9)
	n += 0.35 * sin(ang*5.0 + t*3.3 + r*6.0)
	n = n*0.5 + 0.5
	a := 0.0
	if Mode < 0.5 {
		// 等离子球 / 爆炸：核心亮球 + 湍流边缘火舌
		rad := exp(-r*r*2.6)
		d := r - 0.42 - 0.16*n
		fil := exp(-d*d*18.0)
		a = rad*(0.55 + 0.6*n) + fil*0.5
		a *= 1.0 - smoothstep(0.82, 1.0, r)
	} else if Mode < 1.5 {
		// 扩散光环：半径随 Progress 扩大
		rr := 0.12 + 0.78*Progress + 0.07*n
		d := r - rr
		a = exp(-d*d*90.0)*(0.55 + 0.65*n) + exp(-d*d*18.0)*0.22
	} else {
		// 圣光柱：竖向光柱 + 地面光晕
		px := p.x * (2.6 + 0.8*n)
		corew := exp(-px*px*4.5)
		edge := exp(-px*px*1.4) * 0.35
		vert := 1.0 - smoothstep(0.55, 1.0, abs(p.y))
		a = (corew*(0.6 + 0.5*n) + edge) * vert
		a += exp(-r*r*10.0) * 0.55
	}
	a = clamp(a, 0.0, 1.0)
	// 保持技能主题色：亮部先提亮本色，只有最核心少量混入白光，避免叠加成一团死白
	hot := clamp(a*1.4, 0.0, 1.0)
	base := vec3(Color.x, Color.y, Color.z)
	hotCol := clamp(base*1.22 + vec3(0.08, 0.08, 0.08), 0.0, 1.0)
	col := mix(base, hotCol, hot) + vec3(1.0, 1.0, 1.0)*(hot*hot*hot*0.16)
	alpha := a * Color.w
	return vec4(col*alpha, alpha)
}
`)

// ensureShaders 首次渲染时编译着色器；失败则退化为程序化发光。
func (t *TownE1) ensureShaders() {
	if t.shaderTried {
		return
	}
	t.shaderTried = true
	s, err := ebiten.NewShader(plasmaShaderSrc)
	if err != nil {
		log.Printf("plasma shader init failed, fallback to procedural glow: %v", err)
		return
	}
	t.plasmaShader = s
}

// ---------- 技能释放 ----------

func (t *TownE1) monsterByID(id int) *monster.MonsterAI {
	if id == 0 {
		return nil
	}
	for _, m := range t.MonsterAI {
		if m != nil && m.ID() == id && !m.IsDead() {
			return m
		}
	}
	return nil
}

// nearestMonster 返回离世界坐标 (x,y) 最近且距离不超过 maxDist 的存活怪物。
func (t *TownE1) nearestMonster(x, y, maxDist float64) *monster.MonsterAI {
	var best *monster.MonsterAI
	bestD := maxDist
	for _, m := range t.MonsterAI {
		if m == nil || m.IsDead() {
			continue
		}
		d := math.Hypot(m.FootX()-x, m.FootY()-y)
		if d <= bestD {
			bestD = d
			best = m
		}
	}
	return best
}

// nearestUnvisitedMonster 在连锁闪电弹射时寻找下一个目标。
func (t *TownE1) nearestUnvisitedMonster(x, y, maxDist float64, visited map[int]bool) *monster.MonsterAI {
	var best *monster.MonsterAI
	bestD := maxDist
	for _, m := range t.MonsterAI {
		if m == nil || m.IsDead() || visited[m.ID()] {
			continue
		}
		d := math.Hypot(m.FootX()-x, m.FootY()-y)
		if d <= bestD {
			bestD = d
			best = m
		}
	}
	return best
}

// dealDamage 对怪物造成伤害、弹出伤害数字，并处理击杀掉落。
func (t *TownE1) dealDamage(m *monster.MonsterAI, dmg int, large bool) {
	if m == nil || m.IsDead() {
		return
	}
	if dmg < 1 {
		dmg = 1
	}
	mx, my := m.FootX(), m.FootY()
	dead := m.TakeDamage(dmg)
	t.spawnFloat(mx, my-88, "-"+strconv.Itoa(dmg), 1.0, 0.86, 0.36, large || dead)
	if dead {
		t.onMonsterKilled(m)
	}
}

func rollDamage(min, max int) int {
	if max <= min {
		return min
	}
	return min + rand.Intn(max-min+1)
}

// damageArea 对以 (cx,cy) 为圆心、radius 为半径内的所有怪物造成伤害（可选减速）。
func (t *TownE1) damageArea(cx, cy, radius float64, dmin, dmax, slowTicks int, slowMul float64) int {
	hit := 0
	for _, m := range t.MonsterAI {
		if m == nil || m.IsDead() {
			continue
		}
		if math.Hypot(m.FootX()-cx, m.FootY()-cy) > radius {
			continue
		}
		if slowTicks > 0 {
			m.ApplySlow(slowTicks, slowMul)
		}
		// 先取伤害再结算，技能命中多个目标时各自独立浮动数字
		t.dealDamage(m, rollDamage(dmin, dmax), false)
		hit++
	}
	return hit
}

func (t *TownE1) addVfx(v *skillVfx) {
	if v == nil {
		return
	}
	if len(t.skillVfx) >= 96 {
		t.skillVfx = t.skillVfx[1:]
	}
	t.skillVfx = append(t.skillVfx, v)
}

// CastSkill 执行技能逻辑并生成特效。法力/冷却/学习校验由调用方（玩家）先行完成。
func (t *TownE1) CastSkill(skillID string, px, py, aimX, aimY float64, targetID int) {
	sk := skills.Get(skillID)
	if sk == nil {
		return
	}
	fx, fy := playerFoot(px, py)

	switch sk.ID {
	case "lightning":
		m := t.monsterByID(targetID)
		if m == nil {
			m = t.nearestMonster(aimX, aimY, 90)
		}
		ix, iy := aimX, aimY
		if m != nil {
			ix, iy = m.FootX(), m.FootY()
		}
		t.addVfx(&skillVfx{kind: vfxSkyBolt, x: ix, y: iy, ttl: 22, radius: sk.Radius, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.addVfx(&skillVfx{kind: vfxRing, x: ix, y: iy, ttl: 24, radius: 62, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		if m != nil {
			t.dealDamage(m, rollDamage(sk.DmgMin, sk.DmgMax), false)
		}

	case "chain":
		cur := t.monsterByID(targetID)
		if cur == nil {
			cur = t.nearestMonster(aimX, aimY, 110)
		}
		if cur == nil {
			t.addVfx(&skillVfx{kind: vfxRing, x: aimX, y: aimY, ttl: 24, radius: 70, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
			return
		}
		nodes := []postion{{x: fx, y: fy}}
		visited := map[int]bool{}
		dmgMul := 1.0
		for step := 0; step < 4 && cur != nil; step++ {
			if visited[cur.ID()] {
				break
			}
			visited[cur.ID()] = true
			cx, cy := cur.FootX(), cur.FootY()
			nodes = append(nodes, postion{x: cx, y: cy})
			dmg := int(math.Round(float64(rollDamage(sk.DmgMin, sk.DmgMax)) * dmgMul))
			t.dealDamage(cur, dmg, false)
			t.addVfx(&skillVfx{kind: vfxHitSpark, x: cx, y: cy, ttl: 14, radius: 34, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
			dmgMul *= 0.82
			cur = t.nearestUnvisitedMonster(cx, cy, sk.Radius, visited)
		}
		t.addVfx(&skillVfx{kind: vfxChain, x: fx, y: fy, ttl: 22, nodes: nodes, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})

	case "fireball":
		// 落点限制在施法距离内
		dx, dy := aimX-fx, aimY-fy
		d := math.Hypot(dx, dy)
		if d > sk.Range && sk.Range > 0 {
			aimX, aimY = fx+dx/d*sk.Range, fy+dy/d*sk.Range
		}
		if d < 8 {
			aimX, aimY = fx+30, fy
		}
		t.projectiles = append(t.projectiles, &skillProjectile{
			kind: projFireball, x: fx, y: fy - 26, sx: fx, sy: fy - 26, tx: aimX, ty: aimY,
			speed: 440, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10,
		})
		t.addVfx(&skillVfx{kind: vfxBurst, x: fx, y: fy - 26, ttl: 14, radius: 26, size: 56, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})

	case "frostnova":
		t.damageArea(fx, fy, sk.Radius, sk.DmgMin, sk.DmgMax, 90, 0.5)
		t.addVfx(&skillVfx{kind: vfxFrostNova, x: fx, y: fy, ttl: 40, radius: sk.Radius, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.addVfx(&skillVfx{kind: vfxRing, x: fx, y: fy, ttl: 34, radius: sk.Radius + 8, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})

	case "meteor":
		dx, dy := aimX-fx, aimY-fy
		d := math.Hypot(dx, dy)
		if d > sk.Range && sk.Range > 0 {
			aimX, aimY = fx+dx/d*sk.Range, fy+dy/d*sk.Range
		}
		t.meteors = append(t.meteors, &meteorStrike{
			x: aimX, y: aimY, delay: 48, ttl: 74, radius: sk.Radius, dmgMin: sk.DmgMin, dmgMax: sk.DmgMax,
		})
		t.addVfx(&skillVfx{kind: vfxRing, x: aimX, y: aimY, ttl: 18, radius: sk.Radius, r: 1.0, g: 0.45, b: 0.2, progress0: 0.7, seed: rand.Float64() * 10})

	case "plasma":
		t.damageArea(fx, fy, sk.Radius, sk.DmgMin, sk.DmgMax, 0, 0)
		t.addVfx(&skillVfx{kind: vfxBurst, x: fx, y: fy, ttl: 30, radius: sk.Radius, size: 260, r: 0.85, g: 0.36, b: 1.0, seed: rand.Float64() * 10})
		for i := 0; i < 3; i++ {
			t.addVfx(&skillVfx{
				kind: vfxRing, x: fx, y: fy, ttl: 36, delay: i * 5, radius: sk.Radius + float64(i)*10,
				r: 0.72 + 0.1*float64(i), g: 0.36 + 0.18*float64(i), b: 1.0, seed: rand.Float64() * 10,
			})
		}

	case "missiles":
		m := t.monsterByID(targetID)
		if m == nil {
			m = t.nearestMonster(aimX, aimY, 110)
		}
		for i := 0; i < 3; i++ {
			pr := &skillProjectile{
				kind: projMissile, x: fx, y: fy - 24, sx: fx, sy: fy - 24, tx: aimX, ty: aimY,
				speed: 540, delay: i * 4, r: sk.R, g: sk.G + 0.08*float64(i), b: sk.B, seed: rand.Float64() * 10,
			}
			if m != nil {
				pr.targetID = m.ID()
				pr.tx, pr.ty = m.FootX(), m.FootY()
			}
			t.projectiles = append(t.projectiles, pr)
		}

	case "blink":
		// aimX,aimY 为传送落点的脚底世界坐标
		t.addVfx(&skillVfx{kind: vfxBlinkOut, x: fx, y: fy, ttl: 28, radius: 58, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.addVfx(&skillVfx{kind: vfxBlinkIn, x: aimX, y: aimY, ttl: 32, radius: 72, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.addVfx(&skillVfx{kind: vfxRing, x: aimX, y: aimY, ttl: 30, radius: 88, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})

	case "shield":
		skills.Player.AddShield(skills.ShieldDurationTicks)
		t.addVfx(&skillVfx{kind: vfxShieldBurst, x: fx, y: fy, ttl: 34, radius: 70, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.addVfx(&skillVfx{kind: vfxRing, x: fx, y: fy, ttl: 28, radius: 74, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.spawnFloat(fx, fy-104, "魔法盾", sk.R, sk.G, sk.B, true)

	case "holylight":
		maxHP := status.Config.PlayerMaxHP
		if maxHP > 0 && !status.Config.PlayerDead {
			heal := int(math.Ceil(float64(maxHP) * skills.HealRatio))
			if heal < 1 {
				heal = 1
			}
			if status.Config.PlayerHP+heal > maxHP {
				heal = maxHP - status.Config.PlayerHP
			}
			if heal > 0 {
				status.Config.PlayerHP += heal
				status.Config.PlayerHurtFlash = 0
			}
			t.spawnFloat(fx, fy-100, "+"+strconv.Itoa(heal), 0.55, 1.0, 0.6, true)
		}
		t.addVfx(&skillVfx{kind: vfxHolyLight, x: fx, y: fy, ttl: 54, radius: 90, r: sk.R, g: sk.G, b: sk.B, seed: rand.Float64() * 10})
		t.addVfx(&skillVfx{kind: vfxRing, x: fx, y: fy, ttl: 42, radius: 96, r: 1.0, g: 0.9, b: 0.55, seed: rand.Float64() * 10})
	}
}

// ---------- 特效更新 ----------

func (t *TownE1) updateSkillEffects() {
	// 视觉特效推进
	if len(t.skillVfx) > 0 {
		dst := t.skillVfx[:0]
		for _, e := range t.skillVfx {
			e.age++
			if e.age < e.ttl {
				dst = append(dst, e)
			}
		}
		for i := len(dst); i < len(t.skillVfx); i++ {
			t.skillVfx[i] = nil
		}
		t.skillVfx = dst
	}

	// 投射物推进
	if len(t.projectiles) > 0 {
		dst := t.projectiles[:0]
		for _, p := range t.projectiles {
			p.age++
			if p.age <= p.delay {
				dst = append(dst, p)
				continue
			}
			step := p.speed / 60.0
			if p.kind == projMissile && p.targetID != 0 {
				if m := t.monsterByID(p.targetID); m != nil {
					p.tx, p.ty = m.FootX(), m.FootY()
				} else {
					// 目标已死亡：飞向最后位置后消失
					p.targetID = 0
					p.fade = true
				}
			}
			dx, dy := p.tx-p.x, p.ty-p.y
			dist := math.Hypot(dx, dy)
			if dist <= step || dist < 1e-6 {
				p.x, p.y = p.tx, p.ty
				switch p.kind {
				case projFireball:
					t.explodeFireball(p)
				case projMissile:
					if p.targetID != 0 {
						if m := t.monsterByID(p.targetID); m != nil {
							dmg := rollDamage(8, 12)
							t.dealDamage(m, dmg, false)
						}
					}
					t.addVfx(&skillVfx{kind: vfxHitSpark, x: p.x, y: p.y, ttl: 14, radius: 30, r: p.r, g: p.g, b: p.b, seed: rand.Float64() * 10})
				}
				continue
			}
			p.x += dx / dist * step
			p.y += dy / dist * step
			// 防止飞行物在目标消失后无限飞行
			if p.fade && p.age > 150 {
				continue
			}
			dst = append(dst, p)
		}
		for i := len(dst); i < len(t.projectiles); i++ {
			t.projectiles[i] = nil
		}
		t.projectiles = dst
	}

	// 陨石推进
	if len(t.meteors) > 0 {
		dst := t.meteors[:0]
		for _, ms := range t.meteors {
			ms.age++
			if ms.age >= ms.delay && !ms.struck {
				ms.struck = true
				t.damageArea(ms.x, ms.y, ms.radius, ms.dmgMin, ms.dmgMax, 0, 0)
				t.addVfx(&skillVfx{kind: vfxBurst, x: ms.x, y: ms.y, ttl: 30, radius: ms.radius, size: 300, r: 1.0, g: 0.42, b: 0.16, seed: rand.Float64() * 10})
				t.addVfx(&skillVfx{kind: vfxRing, x: ms.x, y: ms.y, ttl: 34, radius: ms.radius + 12, r: 1.0, g: 0.5, b: 0.2, seed: rand.Float64() * 10})
				t.addVfx(&skillVfx{kind: vfxRing, x: ms.x, y: ms.y, ttl: 42, radius: ms.radius * 0.7, r: 1.0, g: 0.8, b: 0.4, delay: 4, seed: rand.Float64() * 10})
			}
			if ms.age < ms.ttl {
				dst = append(dst, ms)
			}
		}
		for i := len(dst); i < len(t.meteors); i++ {
			t.meteors[i] = nil
		}
		t.meteors = dst
	}
}

func (t *TownE1) explodeFireball(p *skillProjectile) {
	t.damageArea(p.tx, p.ty, 84, 20, 30, 0, 0)
	t.addVfx(&skillVfx{kind: vfxBurst, x: p.tx, y: p.ty, ttl: 28, radius: 84, size: 190, r: 1.0, g: 0.5, b: 0.16, seed: rand.Float64() * 10})
	t.addVfx(&skillVfx{kind: vfxRing, x: p.tx, y: p.ty, ttl: 30, radius: 90, r: 1.0, g: 0.62, b: 0.24, seed: rand.Float64() * 10})
	t.addVfx(&skillVfx{kind: vfxHitSpark, x: p.tx, y: p.ty, ttl: 20, radius: 80, r: 1.0, g: 0.75, b: 0.35, seed: rand.Float64() * 10})
}

// ---------- 特效渲染辅助 ----------

func (t *TownE1) drawAddRect(screen *ebiten.Image, x, y, w, h, r, g, b, a float64) {
	if t.hudWhite == nil || w <= 0 || h <= 0 || a <= 0 {
		return
	}
	op := ebiten.DrawImageOptions{}
	op.Blend = ebiten.BlendLighter
	op.ColorM.Scale(r, g, b, a)
	op.GeoM.Scale(w, h)
	op.GeoM.Translate(x, y)
	screen.DrawImage(t.hudWhite, &op)
}

// drawAddLine 使用叠加混合绘制一条发光线段。
func (t *TownE1) drawAddLine(screen *ebiten.Image, x1, y1, x2, y2, width, r, g, b, a float64) {
	if t.hudWhite == nil {
		return
	}
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	if length < 0.01 || width <= 0 || a <= 0 {
		return
	}
	op := ebiten.DrawImageOptions{}
	op.Blend = ebiten.BlendLighter
	op.ColorM.Scale(r, g, b, a)
	op.GeoM.Scale(length, width)
	op.GeoM.Translate(0, -0.5)
	op.GeoM.Rotate(math.Atan2(dy, dx))
	op.GeoM.Translate(x1, y1)
	screen.DrawImage(t.hudWhite, &op)
}

// drawBolt 绘制一条锯齿状闪电（外层辉光 + 白色亮芯），随时间闪烁。
func (t *TownE1) drawBolt(screen *ebiten.Image, x1, y1, x2, y2, width, r, g, b, a, seed float64) {
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	if length < 1 {
		return
	}
	nx, ny := -dy/length, dx/length
	const segs = 9
	amp := math.Min(18, length*0.09)
	flash := math.Sin(float64(t.tick)*2.3+seed) * 0.5
	px, py := x1, y1
	for i := 1; i <= segs; i++ {
		f := float64(i) / segs
		cx := x1 + dx*f
		cy := y1 + dy*f
		if i < segs {
			// 中间节点向法线方向随机抖动，形成闪电折线
			j := math.Sin(seed*7.1+float64(i)*12.9898+float64(t.tick)*0.9) * 43758.5453
			j = j - math.Floor(j)
			off := (j - 0.5) * 2 * amp
			cx += nx * off
			cy += ny * off
		}
		t.drawAddLine(screen, px, py, cx, cy, width*3.2, r, g, b, a*0.22*(1+0.35*flash))
		t.drawAddLine(screen, px, py, cx, cy, width, math.Min(1, r+0.35), math.Min(1, g+0.3), math.Min(1, b+0.25), a*0.95)
		t.drawAddLine(screen, px, py, cx, cy, width*0.5, 1, 1, 1, a)
		px, py = cx, cy
	}
}

// drawPlasma 使用 Kage 着色器绘制等离子体（mode 0 球/爆炸，1 光环，2 圣光柱），失败时程序化发光兜底。
func (t *TownE1) drawPlasma(screen *ebiten.Image, cx, cy, diameter float64, r, g, b, a, progress float64, mode int, tsec float64) {
	if diameter < 2 || a <= 0 {
		return
	}
	t.ensureShaders()
	if t.plasmaShader == nil {
		// 兜底：叠加几层柔光方块，保证没有着色器时特效依旧可见
		t.drawAddRect(screen, cx-diameter*0.36, cy-diameter*0.36, diameter*0.72, diameter*0.72, r, g, b, a*0.18)
		t.drawAddRect(screen, cx-diameter*0.22, cy-diameter*0.22, diameter*0.44, diameter*0.44, r, g, b, a*0.35)
		t.drawAddRect(screen, cx-diameter*0.09, cy-diameter*0.09, diameter*0.18, diameter*0.18, 1, 1, 1, a*0.6)
		return
	}
	w := int(math.Round(diameter))
	if w < 2 {
		w = 2
	}
	op := &ebiten.DrawRectShaderOptions{}
	op.Blend = ebiten.BlendLighter
	op.GeoM.Translate(cx-float64(w)/2, cy-float64(w)/2)
	op.Uniforms = map[string]any{
		"Time":     float32(tsec),
		"Color":    []float32{float32(r), float32(g), float32(b), float32(a)},
		"Mode":     float32(mode),
		"Progress": float32(progress),
	}
	screen.DrawRectShader(w, w, t.plasmaShader, op)
}

// drawSparks 绘制从中心向外飞散（或向内汇聚）的发光粒子。
func (t *TownE1) drawSparks(screen *ebiten.Image, cx, cy, maxRadius, ageFrac float64, count int, r, g, b, a, seed float64, inward bool) {
	for i := 0; i < count; i++ {
		ang := seed + float64(i)*2.399963 + tseedMinor(i)
		spd := 0.35 + 0.65*math.Abs(math.Sin(seed*1.7+float64(i)*3.13))
		var rad float64
		if inward {
			rad = maxRadius * spd * (1 - ageFrac)
		} else {
			rad = maxRadius * spd * ageFrac
		}
		sx := cx + math.Cos(ang)*rad
		sy := cy + math.Sin(ang)*rad*0.72
		size := 2.8 * (1 - ageFrac*0.55)
		if i%3 == 0 {
			size *= 1.6
		}
		fade := 1 - ageFrac
		if fade < 0 {
			fade = 0
		}
		t.drawAddRect(screen, sx-size/2, sy-size/2, size, size, r, g, b, a*fade)
		t.drawAddRect(screen, sx-size*0.25, sy-size*0.25, size*0.5, size*0.5, 1, 1, 1, a*fade*0.8)
	}
}

func tseedMinor(i int) float64 {
	return math.Sin(float64(i)*7.31+1.7) * 0.6
}

// RenderEffects 在场景上绘制所有技能特效（由引擎在地面物品/飘字之前调用）。
func (t *TownE1) RenderEffects(screen *ebiten.Image, offsetX, offsetY float64) {
	if len(t.skillVfx) == 0 && len(t.projectiles) == 0 && len(t.meteors) == 0 && !skills.Player.ShieldActive() {
		return
	}
	t.ensureShaders()
	timeSec := float64(t.tick) / 60.0

	// ---- 陨石：地面预警圈 + 下坠陨石 ----
	for _, ms := range t.meteors {
		cx, cy := ms.x+offsetX, ms.y+offsetY
		if !ms.struck {
			pulse := 0.5 + 0.5*math.Sin(float64(ms.age)*0.35)
			prog := float64(ms.age) / float64(ms.delay)
			// 预警圈：脉动的橙红色等离子环 + 中心微光
			t.drawPlasma(screen, cx, cy, ms.radius*2.15, 1.0, 0.36, 0.12, 0.55+0.35*pulse, 0.9, 1, timeSec)
			t.drawAddRect(screen, cx-ms.radius*0.5, cy-ms.radius*0.36, ms.radius, ms.radius*0.72, 1.0, 0.35, 0.12, 0.10+0.10*pulse)
			// 落点中心标记
			t.drawAddLine(screen, cx-6, cy-6, cx+6, cy+6, 2, 1, 0.7, 0.4, 0.7)
			t.drawAddLine(screen, cx-6, cy+6, cx+6, cy-6, 2, 1, 0.7, 0.4, 0.7)
			// 最后 20 帧：陨石拖着火焰尾迹从右上砸下
			if prog > 0.55 {
				f := (prog - 0.55) / 0.45
				// 缓入下落
				ef := f * f
				mx := cx + (1-ef)*120
				my := cy - (1-ef)*330
				t.drawAddLine(screen, mx+30, my-86, mx, my, 14, 1.0, 0.45, 0.14, 0.35)
				t.drawAddLine(screen, mx+18, my-52, mx, my, 6, 1.0, 0.72, 0.3, 0.65)
				t.drawPlasma(screen, mx, my, 86, 1.0, 0.5, 0.18, 1.0, 0.4, 0, timeSec*2)
				t.drawSparks(screen, mx+14, my-40, 46, f, 10, 1.0, 0.6, 0.25, 0.7, float64(ms.age)*0.3, false)
			}
		}
	}

	// ---- 各种短时特效 ----
	for _, e := range t.skillVfx {
		if e.age < e.delay {
			continue
		}
		f := float64(e.age-e.delay) / float64(e.ttl-e.delay)
		if f < 0 {
			f = 0
		}
		if f > 1 {
			f = 1
		}
		cx, cy := e.x+offsetX, e.y+offsetY
		switch e.kind {
		case vfxSkyBolt:
			// 天雷：从天空劈下的粗大锯齿闪电 + 落点等离子爆闪
			topX := cx + math.Sin(e.seed*3.1+float64(t.tick)*0.4)*26
			topY := cy - 320
			a := 1.0 - f*0.55
			if f < 0.25 {
				a = 1
			}
			t.drawBolt(screen, topX, topY, cx, cy, 3.2, e.r, e.g, e.b, a, e.seed)
			// 分叉小电弧
			t.drawBolt(screen, (topX+cx)/2, (topY+cy)/2, cx-24, cy-16, 1.6, e.r, e.g, e.b, a*0.7, e.seed+3.3)
			t.drawBolt(screen, (topX+cx)/2+8, (topY+cy)/2, cx+22, cy-6, 1.4, e.r, e.g, e.b, a*0.6, e.seed+6.1)
			t.drawPlasma(screen, cx, cy-10, 130+60*f, e.r, e.g, e.b, (1-f)*0.95, f, 0, timeSec*2)
			t.drawPlasma(screen, cx, cy, 150, e.r, e.g, e.b, (1-f)*0.7, f, 1, timeSec)
			t.drawSparks(screen, cx, cy, 78, f, 14, e.r, e.g, e.b, 0.9, e.seed, false)

		case vfxChain:
			if len(e.nodes) >= 2 {
				a := 1.0 - f*0.6
				if f < 0.6 {
					a = 1
				}
				for i := 0; i+1 < len(e.nodes); i++ {
					x1, y1 := e.nodes[i].x+offsetX, e.nodes[i].y+offsetY-18
					x2, y2 := e.nodes[i+1].x+offsetX, e.nodes[i+1].y+offsetY-18
					t.drawBolt(screen, x1, y1, x2, y2, 2.6, e.r, e.g, e.b, a, e.seed+float64(i)*2.7)
					// 偶尔分出小叉
					t.drawBolt(screen, (x1+x2)/2, (y1+y2)/2, x2+(x2-x1)*0.08, y2+22, 1.3, e.r, e.g, e.b, a*0.55, e.seed+float64(i)*5.1+1.3)
				}
				for i := 1; i < len(e.nodes); i++ {
					nx, ny := e.nodes[i].x+offsetX, e.nodes[i].y+offsetY-18
					t.drawPlasma(screen, nx, ny, 54, e.r, e.g, e.b, a*0.85, f, 0, timeSec*2)
				}
				t.drawPlasma(screen, e.nodes[0].x+offsetX, e.nodes[0].y+offsetY-18, 44, e.r, e.g, e.b, a*0.8, f, 0, timeSec*2)
			}

		case vfxBurst:
			size := e.size * (0.55 + 0.65*f)
			t.drawPlasma(screen, cx, cy, size, e.r, e.g, e.b, 1-f*0.85, f, 0, timeSec*2)
			if e.radius > 20 {
				t.drawSparks(screen, cx, cy, e.radius*1.15, f, 18, e.r, e.g, e.b, 0.95, e.seed, false)
			}

		case vfxRing:
			prog := e.progress0 + (1-e.progress0)*f
			diam := e.radius * 2 * (0.55 + 0.55*f)
			if e.progress0 > 0.5 {
				// 预警/固定半径环：不扩大，只脉动
				prog = e.progress0
				diam = e.radius * 2.15
			}
			t.drawPlasma(screen, cx, cy, diam, e.r, e.g, e.b, (1-f*0.85)*0.95, prog, 1, timeSec)
			t.drawSparks(screen, cx, cy, e.radius*(0.4+0.65*f), f, 12, e.r, e.g, e.b, 0.75, e.seed+0.8, false)

		case vfxFrostNova:
			a := 1 - f*0.85
			// 冰霜冲击环（两层偏蓝的寒冰环，避免叠加成纯白）
			t.drawPlasma(screen, cx, cy, e.radius*2.1, 0.32, 0.8, 1.0, a*0.8, 0.15+0.8*f, 1, timeSec*1.4)
			t.drawPlasma(screen, cx, cy, e.radius*1.5, 0.42, 0.86, 1.0, a*0.55, 0.25+0.7*f, 1, timeSec*1.4+1.3)
			// 放射状冰棱
			shards := 18
			for i := 0; i < shards; i++ {
				ang := e.seed + float64(i)*(2*math.Pi/float64(shards)) + math.Sin(e.seed*3+float64(i))*0.35
				r1 := e.radius * (0.25 + 0.55*f)
				r2 := r1 + 26 + 12*math.Sin(float64(i)*2.7+e.seed)
				x1, y1 := cx+math.Cos(ang)*r1, cy+math.Sin(ang)*r1*0.68
				x2, y2 := cx+math.Cos(ang)*r2, cy+math.Sin(ang)*r2*0.68
				t.drawAddLine(screen, x1, y1, x2, y2, 2.2, 0.55, 0.88, 1.0, a*0.8)
				t.drawAddLine(screen, x1, y1, x2, y2, 0.9, 0.9, 0.98, 1.0, a*0.9)
			}
			t.drawSparks(screen, cx, cy, e.radius*(0.5+0.5*f), f, 22, 0.75, 0.95, 1.0, 0.9, e.seed, false)

		case vfxBlinkOut:
			// 离开：向内收束的蓝色光环与向心粒子
			prog := 1 - f*0.8
			t.drawPlasma(screen, cx, cy, e.radius*2.4*(0.4+0.6*(1-f)), e.r, e.g, e.b, (1-f)*0.95, prog, 1, timeSec*1.6)
			t.drawSparks(screen, cx, cy, e.radius*1.2, f, 14, e.r, e.g, e.b, 0.9, e.seed, true)
			t.drawPlasma(screen, cx, cy, 70*(1-f), 0.7, 0.92, 1.0, (1-f)*0.9, f, 0, timeSec*2)

		case vfxBlinkIn:
			// 到达：亮的青色等离子爆闪 + 向外扩散光环
			t.drawPlasma(screen, cx, cy, 60+150*f, e.r+0.25, e.g+0.08, 1.0, (1-f)*0.95, f, 0, timeSec*2)
			t.drawPlasma(screen, cx, cy, e.radius*2.3, e.r, e.g, e.b, (1-f)*0.95, 0.1+0.85*f, 1, timeSec)
			t.drawSparks(screen, cx, cy, e.radius*1.2, f, 16, e.r+0.2, e.g, e.b, 0.95, e.seed, false)

		case vfxHolyLight:
			a := 1 - f
			if f < 0.15 {
				a = 1
			}
			// 竖向圣光柱（着色器 Mode 2），底端落在脚底
			colW, colH := 180, 340
			t.drawPillar(screen, cx, cy, colW, colH, e.r, e.g, e.b, a, timeSec*1.5)
			// 上升的金色光点
			for i := 0; i < 12; i++ {
				ang := e.seed + float64(i)*2.399963
				rad := 18 + 26*math.Abs(math.Sin(e.seed*2+float64(i)*1.9))
				px := cx + math.Cos(ang)*rad
				py := cy - 8 - f*120 - float64(i%4)*18
				sz := 3.0
				t.drawAddRect(screen, px-sz/2, py-sz/2, sz, sz, 1.0, 0.9, 0.5, a*0.9)
				t.drawAddRect(screen, px-sz, py-sz, sz*2, sz*2, 1.0, 0.8, 0.35, a*0.25)
			}
			t.drawSparks(screen, cx, cy, 120, f, 18, 1.0, 0.88, 0.5, 0.85, e.seed, false)

		case vfxShieldBurst:
			t.drawPlasma(screen, cx, cy, 80+170*f, e.r, e.g, e.b, (1-f)*0.9, f, 0, timeSec*2)
			t.drawPlasma(screen, cx, cy, e.radius*2.6, e.r, e.g, e.b, (1-f)*0.9, 0.1+0.8*f, 1, timeSec)

		case vfxHitSpark:
			t.drawPlasma(screen, cx, cy, 34+e.radius*f, e.r, e.g, e.b, (1-f)*0.9, f, 0, timeSec*2)
			t.drawSparks(screen, cx, cy, e.radius, f, 9, e.r, e.g, e.b, 0.9, e.seed, false)
		}
	}

	// ---- 投射物 ----
	for _, p := range t.projectiles {
		if p.age <= p.delay {
			continue
		}
		cx, cy := p.x+offsetX, p.y+offsetY
		if p.kind == projFireball {
			// 拖尾：沿飞行反方向画渐隐等离子球
			dx, dy := p.tx-p.x, p.ty-p.y
			d := math.Hypot(dx, dy)
			if d > 1 {
				ux, uy := dx/d, dy/d
				for i := 1; i <= 4; i++ {
					back := float64(i) * 13
					t.drawPlasma(screen, cx-ux*back, cy-uy*back, 44-float64(i)*8, 1.0, 0.48-float64(i)*0.07, 0.16, 0.45-float64(i)*0.09, 0.5, 0, timeSec*2+float64(i))
				}
			}
			t.drawPlasma(screen, cx, cy, 62, p.r, p.g, p.b, 1.0, 0.4, 0, timeSec*2)
			t.drawAddRect(screen, cx-3, cy-3, 6, 6, 1, 0.95, 0.75, 0.95)
			t.drawSparks(screen, cx, cy, 30, 0.5, 6, 1.0, 0.65, 0.25, 0.7, p.seed+float64(t.tick)*0.1, false)
		} else {
			dx, dy := p.tx-p.x, p.ty-p.y
			d := math.Hypot(dx, dy)
			if d > 1 {
				ux, uy := dx/d, dy/d
				for i := 1; i <= 3; i++ {
					back := float64(i) * 10
					t.drawAddRect(screen, cx-ux*back-2.5, cy-uy*back-2.5, 5, 5, p.r, p.g, p.b, 0.45-float64(i)*0.12)
				}
			}
			t.drawPlasma(screen, cx, cy, 38, p.r, p.g, p.b, 1.0, 0.3, 0, timeSec*2+p.seed)
			t.drawAddRect(screen, cx-2.5, cy-2.5, 5, 5, 1, 1, 1, 0.95)
		}
	}

	// ---- 魔法盾：环绕玩家的等离子护盾球 ----
	if skills.Player.ShieldActive() {
		fx, fy := playerFoot(t.playerX, t.playerY)
		cx, cy := fx+offsetX, fy+offsetY-22
		pulse := 0.5 + 0.5*math.Sin(float64(t.tick)*0.14)
		alpha := 0.42 + 0.16*pulse
		if skills.Player.ShieldFlash > 0 {
			alpha = 0.85
		}
		life := 1.0
		if skills.Player.ShieldMaxTicks > 0 {
			life = float64(skills.Player.ShieldTicks) / float64(skills.Player.ShieldMaxTicks)
		}
		// 将到期时闪烁提醒
		if life < 0.2 && (t.tick/4)%2 == 0 {
			alpha *= 0.45
		}
		size := 100 + pulse*8
		// 护盾主体做成半透明能量球，避免遮住角色；外圈光环更亮
		t.drawPlasma(screen, cx, cy, size, 0.3, 0.74, 1.0, alpha*0.42, 0.25+0.15*pulse, 0, timeSec*1.2)
		t.drawPlasma(screen, cx, cy, size*1.16, 0.45, 0.86, 1.0, alpha*0.95, 0.72+0.08*math.Sin(float64(t.tick)*0.08), 1, timeSec)
		// 环绕护盾飞行的三颗符文光点
		for i := 0; i < 3; i++ {
			ang := float64(t.tick)*0.07 + float64(i)*(2*math.Pi/3)
			px := cx + math.Cos(ang)*40
			py := cy + math.Sin(ang)*20
			t.drawAddRect(screen, px-3, py-3, 6, 6, 0.55, 0.9, 1.0, 0.9)
			t.drawAddRect(screen, px-6, py-6, 12, 12, 0.4, 0.8, 1.0, 0.25)
		}
	}
}

// drawPillar 绘制竖向光柱（着色器 Mode 2），失败时用叠加矩形兜底。
func (t *TownE1) drawPillar(screen *ebiten.Image, cx, baseY float64, w, h int, r, g, b, a, tsec float64) {
	t.ensureShaders()
	x := int(cx) - w/2
	y := int(baseY) - h + 40
	if t.plasmaShader == nil {
		t.drawAddRect(screen, float64(x)+float64(w)*0.3, float64(y), float64(w)*0.4, float64(h), r, g, b, a*0.35)
		t.drawAddRect(screen, float64(x)+float64(w)*0.42, float64(y), float64(w)*0.16, float64(h), 1, 1, 0.9, a*0.5)
		return
	}
	op := &ebiten.DrawRectShaderOptions{}
	op.Blend = ebiten.BlendLighter
	op.GeoM.Translate(float64(x), float64(y))
	op.Uniforms = map[string]any{
		"Time":     float32(tsec),
		"Color":    []float32{float32(r), float32(g), float32(b), float32(a)},
		"Mode":     float32(2),
		"Progress": float32(0.0),
	}
	screen.DrawRectShader(w, h, t.plasmaShader, op)
}
