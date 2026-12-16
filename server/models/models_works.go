package models

import "time"

const (
	WorkChannelTrajectory = "trajectory" // 人生轨迹
	WorkChannelWatch      = "watch"      // 影音观止
)

// WorkChannels 返回全部合法频道，供列表校验。
func WorkChannels() []string {
	return []string{WorkChannelTrajectory, WorkChannelWatch}
}

// IsWorkChannel 判断频道是否合法。
func IsWorkChannel(channel string) bool {
	return channel == WorkChannelTrajectory || channel == WorkChannelWatch
}

// ExternalWork 是一张指向站外的作品卡：标题、封面与一句摘要留在本库，
// 正文本身在 SourceURL（如七牛托管的图解长文 / 精读报告）。
// Origin 记录原始出处（例如「B站 · 某某访谈」），用于卡片上的来源标注。
type ExternalWork struct {
	Base
	Channel   string   `gorm:"size:16;index;not null" json:"channel"`
	Title     string   `gorm:"size:200;not null" json:"title"`
	Summary   string   `gorm:"size:500" json:"summary"`
	SourceURL string   `gorm:"size:1000;not null" json:"sourceURL"`
	CoverURL  string   `gorm:"size:1000" json:"coverURL"`
	Origin    string   `gorm:"size:200" json:"origin"`
	Tags      []string `gorm:"type:text;serializer:json" json:"tags"`
	// DedupeKey 由推送方（illustrated-book）带上的稳定键，重复推送同一作品只更新元数据。
	DedupeKey   string     `gorm:"size:128;index" json:"-"`
	Visible     bool       `gorm:"not null;default:true" json:"visible"`
	Sort        int        `json:"sort"`
	PublishedAt *time.Time `json:"publishedAt"`
}

// TableName 返回对应数据表名。
func (ExternalWork) TableName() string { return "external_works" }

// UGC 审核状态（留言墙/提问箱共用三态；勘误用 open/fixed/rejected）。
const (
	ModerationPending  = "pending"
	ModerationApproved = "approved"
	ModerationRejected = "rejected"

	ErratumOpen     = "open"
	ErratumFixed    = "fixed"
	ErratumRejected = "rejected"

	QuestionPending  = "pending"
	QuestionAnswered = "answered"
	QuestionRejected = "rejected"
)

// Shout 是留言墙上的一条短消息。默认 pending，审核通过后才公开。
// 内容纯文本渲染，禁止 Markdown，防 XSS。IP 只用于防刷，不出库。
type Shout struct {
	Base
	UserID  uint   `gorm:"index" json:"userID"`
	User    User   `gorm:"foreignKey:UserID" json:"user"`
	Content string `gorm:"size:500" json:"content"`
	Status  string `gorm:"size:16;index;default:pending" json:"status"`
	IP      string `gorm:"size:64" json:"-"`
	// 审核留痕：谁在处理、何时处理、驳回理由（仅驳回时有值）。
	HandledBy uint       `gorm:"index" json:"handledBy"`
	HandledAt *time.Time `json:"handledAt"`
	Reason    string     `gorm:"size:200" json:"reason"`
}

// TableName 返回动态数据表名。
func (Shout) TableName() string { return "shouts" }

// Erratum 保留历史勘误记录。
// Excerpt 由前端选中文本传入，后端截断到 300 字；只显示“一位读者”，不暴露身份。
type Erratum struct {
	Base
	DocumentID uint       `gorm:"index;not null" json:"documentID"`
	UserID     uint       `gorm:"index" json:"userID"`
	Excerpt    string     `gorm:"size:300" json:"excerpt"`
	Content    string     `gorm:"size:1000" json:"content"`
	Status     string     `gorm:"size:16;index;default:open" json:"status"`
	FixedAt    *time.Time `json:"fixedAt"`
	HandledBy  uint       `gorm:"index" json:"handledBy"`
	HandledAt  *time.Time `json:"handledAt"`
	Reason     string     `gorm:"size:200" json:"reason"`
}

// TableName 返回勘误数据表名。
func (Erratum) TableName() string { return "errata" }

// Question 是提问箱的一条提问。未回答（pending）公众不可见；
// 匿名只对公众匿名，UserID 仍落库用于防刷。回答走 Markdown 渲染。
type Question struct {
	Base
	UserID     uint       `gorm:"index" json:"userID"`
	User       User       `gorm:"foreignKey:UserID" json:"user"`
	Anonymous  bool       `gorm:"not null;default:false" json:"anonymous"`
	Content    string     `gorm:"size:1000" json:"content"`
	Answer     string     `gorm:"type:text" json:"answer"`
	Status     string     `gorm:"size:16;index;default:pending" json:"status"`
	AnsweredAt *time.Time `json:"answeredAt"`
	Public     bool       `gorm:"not null;default:false" json:"public"`
	HandledBy  uint       `gorm:"index" json:"handledBy"`
	HandledAt  *time.Time `json:"handledAt"`
	Reason     string     `gorm:"size:200" json:"reason"`
}

// TableName 返回问答数据表名。
func (Question) TableName() string { return "questions" }

// CollectionItem 是策展里的一个条目，kind 白名单只允许 article/doc/media。
type CollectionItem struct {
	Kind string `json:"kind"`
	ID   uint   `json:"id"`
	Note string `json:"note"`
}

// Collection 是策展合集：Official=true 为站主官方策展，否则为读者自建合集。
// Visibility 为 public/private；Items 用 serializer:json 存切片。
// Status 走统一审核队列（pending/approved/rejected）：读者新建的公开合集默认 pending，
// 审核通过后才出现在 /collections；官方策展与私有合集创建立即可见。
type Collection struct {
	Base
	Title       string           `gorm:"size:200;not null" json:"title"`
	Description string           `gorm:"size:1000" json:"description"`
	OwnerID     uint             `gorm:"index;not null" json:"ownerID"`
	Owner       User             `gorm:"foreignKey:OwnerID" json:"owner"`
	Official    bool             `gorm:"index" json:"official"`
	Visibility  string           `gorm:"size:16;default:public" json:"visibility"`
	Status      string           `gorm:"size:16;index;default:approved" json:"status"`
	Items       []CollectionItem `gorm:"type:text;serializer:json" json:"items"`
	Tags        []string         `gorm:"type:text;serializer:json" json:"tags"`
	HandledBy   uint             `gorm:"index" json:"handledBy"`
	HandledAt   *time.Time       `json:"handledAt"`
	Reason      string           `gorm:"size:200" json:"reason"`
}

// TableName 返回合集数据表名。
func (Collection) TableName() string { return "collections" }
