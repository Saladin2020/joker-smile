# Joker Smile Brain

ระบบเทรด MT4 แบบ **lab → learn → promote → live**  
แยกคนละชุดจาก [Joker Multi-Brain](https://github.com/Saladin2020/joker-multi-brain) (EXE / magic / IPC / DB / EA คนละตัว)

| | Multi-Brain | **Smile** |
|--|-------------|-----------|
| Brain | `joker-brain.exe` → `:8080` | `joker-smile-brain.exe` → `:8081` |
| Magic | `240319` | `250701` |
| EA | `JokerMultiBrain.mq4` | `JokerSmileBrain.mq4` |
| IPC | `Common\Files\joker\` | `Common\Files\smile\` |
| DB | `data/joker.db` | `data/smile.db` |

> **ค่าเริ่มต้น `paper_mode=true`** — เรียนและ explore ได้ โดยไม่เปิดออเดอร์จริง จนกว่าจะปิด paper

---

## แผนผังภาพรวม

```mermaid
flowchart TB
  subgraph MT4["MT4 Terminal"]
    EA["JokerSmileBrain.mq4<br/>magic 250701"]
    CHART["Charts · ticks · positions"]
  end

  subgraph IPC["IPC Common/Files/smile"]
    MKT["market.json"]
    SIG["signal.json"]
    HIST["history.json"]
    RES["results.json"]
  end

  subgraph BRAIN["Smile Brain :8081"]
    ENG["Engine loop"]
    LAB["Lab explore"]
    MLP["Deep MLP 16-48-24-2+12"]
    MAN["Manage BE / trail / partial"]
    WEB["Dashboard + API"]
    DB[(smile.db)]
  end

  CHART --> EA
  EA -->|write| MKT
  EA -->|write| HIST
  EA -->|write| RES
  ENG -->|read| MKT
  ENG -->|read| HIST
  ENG -->|read| RES
  ENG --> LAB
  ENG --> MLP
  ENG --> MAN
  ENG -->|write| SIG
  SIG --> EA
  LAB --> DB
  MLP --> DB
  WEB --> ENG
  WEB --> DB
```

---

## วงจรเรียนรู้ (หัวใจของ Smile)

Smile **ไม่เดาทิศตลาดก่อน** — สุ่มทดลองใน Lab แล้วเก็บบทเรียนจากผลจริง

```mermaid
flowchart LR
  A["1 · Explore<br/>สุ่ม buy/sell<br/>lab หรือ MT4"] --> B["2 · Hold<br/>track MFE / MAE"]
  B --> C["3 · Close<br/>TP / SL / time / manage / manual"]
  C --> D["4 · Episode<br/>bucket + side + factors<br/>+ excursion"]
  D --> E["5 · Pattern stats<br/>N · hit · expect"]
  E --> F{"6 · Promote<br/>gates?"}
  F -->|ผ่าน| G["7 · Live pattern<br/>match แล้วเข้าไม้"]
  F -->|ไม่ผ่าน| A
  G --> H["8 · Manage<br/>MLP + excursion adjust"]
  H --> C
  D --> I["MLP Train<br/>side + params"]
  I --> H
```

### รายละเอียดทีละขั้น

1. **Explore (Lab)**  
   Brain สุ่มเปิดไม้เสมือนต่อคู่เงิน (หรือส่ง `smile_explore` ไป MT4 เมื่อ `paper_mode=false`) เพื่อเก็บตัวอย่างในหลายสภาพตลาด ไม่ยึดสมมติว่า “ควร buy”

2. **Bucket = รหัสสภาพตลาด**  
   จาก RSI / Sto / momentum / range / session / news ฯลฯ → สตริงเช่น `EURUSDm|r0_m1_g0_…`  
   แพทเทิร์น = **คู่เงิน + bucket + side**

3. **ปิดไม้ → Episode**  
   ถ้าฝั่งที่ออกถูก → เสริมสถิติฝั่งนั้น  
   ถ้าผิด → เรียนว่าฝั่งตรงข้ามน่าจะดีกว่าในสภาพเดิม  
   เก็บ **MFE / MAE / t_mfe / t_mae** เพื่อสอนการออกไม้

4. **Promote**  
   เมื่อ `N ≥ min_n`, `hit ≥ min_hit`, `expect ≥ expect_bps` → `lab → candidate → live`  
   (ตั้ง `smile_auto_promote` ได้)

5. **Live**  
   เทรด `smile_live` เฉพาะตอน factor ปัจจุบัน match แพทเทิร์นที่ promote แล้ว  
   ไม่ใช่ทุกไม้ explore

6. **Manage**  
   MLP แนะนำ BE / trail / partial  
   แล้ว **AdjustParamsForPath** ปรับตาม floating MFE/MAE (เช่น giveback สูง → bank เร็วขึ้น)

---

## สถาปัตยกรรมซอฟต์แวร์

```mermaid
flowchart TB
  subgraph UI["Web UI :8081"]
    TABS["Overview · MT4 · Positions · Risk<br/>Lab · Charts · News · MCP · Journal"]
  end

  subgraph API["Go API"]
    H["/api/health /status /lab /charts…"]
    MCP["MCP tools smile_*"]
  end

  subgraph CORE["internal/"]
    E["engine — decide · smile · manage · excursion · backtest"]
    M["ml — FeatureVector · MLP · ParamTargets"]
    N["news — calendar · veto"]
    S["store — IPC JSON"]
    D["db — sqlite episodes · patterns · trades"]
  end

  TABS --> H
  MCP --> H
  H --> E
  E --> M
  E --> N
  E --> S
  E --> D
```

| โมดูล | หน้าที่ |
|--------|---------|
| `JokerSmileBrain.mq4` | อ่าน/เขียน IPC, ส่งออเดอร์, รายงาน HL history, ปิดตาม signal |
| `brain/internal/engine` | ตัดสินใจ, lab, promote, manage, MAE/MFE |
| `brain/internal/ml` | MLP เข้าไม้ + หัว policy (TP/SL/hold/risk/BE/trail/partial/veto) |
| `brain/web` | Dashboard (embed ใน binary) |
| `mcp/` | Cursor MCP (`smile_health`, `smile_lab`, …) |

---

## MFE / MAE (excursion)

```mermaid
flowchart LR
  OPEN["ไม้เปิด"] --> TRACK["ทุก tick<br/>update MFE / MAE"]
  TRACK --> UI["UI · Risk Excursion adjust<br/>Charts scatter"]
  TRACK --> CLOSE["ตอนปิด<br/>ใส่ features_json"]
  CLOSE --> TRAIN["ParamTargets<br/>สอน manage"]
  TRACK --> ADJ["AdjustParamsForPath<br/>ตอน manage สด"]
```

- **ไม่ใส่ใน FeatureVector ตอนเข้าไม้** (กัน label leak)
- ใช้ตอน **เทรน manage** และ **ปรับ threshold ตอนถือไม้**

---

## รันระบบ

### 1) Brain

```powershell
.\scripts\run-smile-brain.ps1
```

Dashboard: [http://127.0.0.1:8081](http://127.0.0.1:8081)

หรือจากโฟลเดอร์ `brain/`:

```powershell
go build -o joker-smile-brain.exe .
.\joker-smile-brain.exe -addr 127.0.0.1:8081 -project ..
```

### 2) MT4 EA

1. Compile `JokerSmileBrain.mq4` ใน MetaEditor  
2. ติดบนชาร์ต (แนะนำ M5) · AutoTrading เปิด  
3. ตรวจ magic `250701` และโฟลเดอร์ IPC `Common\Files\smile\`

### 3) Paper → Live

| การตั้งค่า | ความหมาย |
|------------|----------|
| `paper_mode=true` | เรียนใน lab / ไม่ส่งออเดอร์จริง |
| `paper_mode=false` | explore/live ส่งสัญญาณไป MT4 ได้ |
| `smile_live` | ไม้จากแพทเทิร์นที่ promote แล้ว |
| `smile_explore` | ไม้สำรวจเก็บข้อมูล (ยังไม่ใช่ promote) |

---

## API หลัก

| Endpoint | หน้าที่ |
|----------|---------|
| `GET /api/health` | สุขภาพ + smile stats + MLP |
| `GET /api/status` | market + positions + manage_adjust |
| `GET /api/lab` | patterns + lab open + gates |
| `POST /api/lab/promote?bucket=` | promote |
| `POST /api/lab/demote?bucket=` | demote |
| `GET /api/charts` | equity / hold / MFE·MAE scatter |
| `GET /api/settings` | อ่าน/แพตช์ settings |
| `POST /api/close-trade` | ปิดไม้จริง + เรียน manual |
| `GET /api/news` | ปฏิทินข่าว |

MCP (Cursor): `smile_health`, `smile_status`, `smile_lab`, `smile_mlp`, `smile_charts`, …

---

## Risk ใน Dashboard

แท็บ **Risk** แสดง:

- Portfolio / entry sizing / hard gates / manage+MLP  
- **Excursion adjust** — เปรียบ `BE · Trail · Partial` แบบ base → หลังปรับจาก MFE/MAE ของไม้เปิด

---

## Disclaimer

ซอฟต์แวร์นี้สำหรับการศึกษาและทดลองเท่านั้น  
การเทรดมีความเสี่ยง — ใช้ `paper_mode` จนกว่าจะเข้าใจระบบและยอมรับความเสี่ยงเอง

---

## License

ใช้ส่วนตัว / แชร์สาธารณะตามที่เจ้าของ repo กำหนด — ไม่มีการรับประกันผลกำไร
