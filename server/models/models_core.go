package models

import "time"

const (
	KindArticle = "article"
	KindDoc     = "doc"
	KindReading = "reading"
	KindReport  = "report"

	StatusDraft     = "draft"
	StatusScheduled = "scheduled"
	StatusPublished = "published"

	RoleSuperAdmin = "super_admin"
	RoleAdmin      = "admin"
	RoleUser       = "user"

	NotifyLike          = "like"
	NotifyComment       = "comment"
	NotifyFollow        = "follow"
	NotifyMention       = "mention"
	NotifyAccessRequest = "access_request"
	NotifyAccessResult  = "access_result"
	NotifyModeration    = "moderation"

	AccessPending   = "pending"
	AccessApproved  = "approved"
	AccessDenied    = "denied"
	AccessCancelled = "cancelled"

	MessageText  = "text"
	MessageImage = "image"

	// 项目只有两档状态：还在做（active）与已归档（archived）。
	ProjectStatusActive   = "active"
	ProjectStatusArchived = "archived"
)

// CoreKinds 是「文章 + 文档」这两类通用内容 kind。所有无 kind 参数的公开读接口
// （文章列表、知识库、搜索、标签云、首页卡片、时间线、sitemap、RSS）都必须显式
// 限定到这份白名单，新增 kind 才不会串味进旧口径。
func CoreKinds() []string {
	return []string{KindArticle, KindDoc}
}

func ContentKinds() []string {
	return CoreKinds()
}

// IsCoreKind 判断某个 kind 是否属于通用内容（文章/文档）。
func IsCoreKind(kind string) bool {
	return kind == KindArticle || kind == KindDoc
}

// IsContentKind 判断某个 kind 是否为 documents 表允许的内容类型。
func IsContentKind(kind string) bool {
	return IsCoreKind(kind)
}

// AskKinds 仅检索当前支持的内容类型。
func AskKinds() []string {
	return ContentKinds()
}

type Base struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type User struct {
	Base
	Username    string     `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Nickname    string     `gorm:"size:32;not null" json:"nickname"`
	Email       string     `gorm:"size:128" json:"email"`
	Password    string     `gorm:"size:128;not null" json:"-"`
	Bio         string     `gorm:"size:255" json:"bio"`
	Role        string     `gorm:"size:16;not null;default:user" json:"role"`
	QQOpenID    string     `gorm:"size:64;index" json:"-"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	AuthEpoch   int        `gorm:"not null;default:0" json:"-"`
}

// UserSession 记录每次签发的登录令牌，用于设备列表和会话撤销。
type UserSession struct {
	Base
	UserID     uint       `gorm:"index;not null" json:"userID"`
	TokenID    string     `gorm:"size:64;uniqueIndex;not null" json:"-"`
	IP         string     `gorm:"size:64" json:"ip"`
	UserAgent  string     `gorm:"size:255" json:"userAgent"`
	Device     string     `gorm:"size:64" json:"device"`
	LastSeenAt time.Time  `json:"lastSeenAt"`
	ExpiresAt  time.Time  `gorm:"index" json:"expiresAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	// Kind 区分「网页登录会话」与「长期 API 令牌」：API 令牌给脚本/外部工具
	// （如 illustrated-book）用 Bearer 调用，在设备列表里单独标识并展示名字。
	Kind string `gorm:"size:16;not null;default:web" json:"kind"`
	// Label 是 API 令牌的人读名字（如「illustrated-book」）；网页会话为空。
	Label string `gorm:"size:64" json:"label"`
}

// Attachment 是随文章/文档一起保存的附件，可以是一个上传文件，也可以是一个外部链接。
// 文件本体存放在图片存储中，这里只保留展示和下载所需的信息。
type Attachment struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Size  int64  `json:"size"`
	MIME  string `json:"mime"`
}

// Document 同时承载博客文章（article）与知识库文档（doc）。
// 文档通过 ParentID 组成树，文章始终是平的。
type Document struct {
	Base
	Kind          string       `gorm:"size:16;index;not null" json:"kind"`
	Title         string       `gorm:"size:200;not null" json:"title"`
	Abstract      string       `gorm:"size:500" json:"abstract"`
	Content       string       `gorm:"type:longtext" json:"content,omitempty"`
	Attachments   []Attachment `gorm:"type:text;serializer:json" json:"attachments"`
	AuthorID      uint         `gorm:"index" json:"authorID"`
	Author        User         `gorm:"foreignKey:AuthorID" json:"author"`
	ParentID      *uint        `gorm:"index" json:"parentID"`
	CategoryID    *uint        `gorm:"index" json:"categoryID"`
	Category      *Category    `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	SeriesID      *uint        `gorm:"index" json:"seriesID"`
	SeriesOrder   int          `json:"seriesOrder"`
	Series        *Series      `gorm:"foreignKey:SeriesID" json:"series,omitempty"`
	Tags          []string     `gorm:"type:text;serializer:json" json:"tags"`
	Status        string       `gorm:"size:16;index;not null;default:draft" json:"status"`
	Private       bool         `gorm:"not null;default:false" json:"private"`
	SearchHidden  bool         `gorm:"not null;default:false" json:"searchHidden"`
	PublishAt     *time.Time   `json:"publishAt"`
	Pinned        bool         `json:"pinned"`
	OpenComment   bool         `gorm:"not null" json:"openComment"`
	DedupeKey     string       `gorm:"size:64;index" json:"-"` // 批量发布幂等键，尽力去重，见 handlers.sanitizeDedupeKey
	Sort          int          `json:"sort"`
	ViewCount     int          `json:"viewCount"`
	LikeCount     int          `json:"likeCount"`
	CommentCount  int          `json:"commentCount"`
	FavoriteCount int          `json:"-"`
	PublishedAt   *time.Time   `json:"publishedAt"`
	// 仅保留历史沙箱和活文档的数据库字段。
	Runnable       bool   `gorm:"not null;default:false" json:"-"`
	RunnableConfig string `gorm:"size:500" json:"-"`
	LiveDoc        bool   `gorm:"not null;default:false" json:"-"`
	LiveDocScope   string `gorm:"size:500" json:"-"`

	// 改稿缓冲：已发布内容再次编辑时，草稿先落在这里，线上正文保持原样，
	// 点「更新并发布」才覆盖。DraftUpdatedAt 为 nil 表示没有未发布的修改。
	// 这是创作链路唯一"不可逆"环节的缓冲层：改错字、两人同改、手机补一句都不会直接上线。
	DraftTitle     string     `gorm:"size:200" json:"draftTitle,omitempty"`
	DraftAbstract  string     `gorm:"size:500" json:"draftAbstract,omitempty"`
	DraftContent   string     `gorm:"type:longtext" json:"draftContent,omitempty"`
	DraftTags      []string   `gorm:"type:text;serializer:json" json:"draftTags,omitempty"`
	DraftUpdatedAt *time.Time `json:"draftUpdatedAt,omitempty"`
	DraftUpdatedBy uint       `json:"draftUpdatedBy,omitempty"`
}

// Series 是文章的合集/系列，按 SeriesOrder 排序。
type Series struct {
	Base
	Title       string   `gorm:"size:120;not null" json:"title"`
	Description string   `gorm:"size:500" json:"description"`
	AuthorID    uint     `gorm:"index" json:"authorID"`
	Author      User     `gorm:"foreignKey:AuthorID" json:"author"`
	Tags        []string `gorm:"type:text;serializer:json" json:"tags"`
}

// TableName 返回对应数据表名。
func (Series) TableName() string { return "series" }

// Category 只用于文章；文档仍通过 ParentID 组成目录树。
type Category struct {
	Base
	Name string `gorm:"size:32;uniqueIndex;not null" json:"name"`
	Sort int    `json:"sort"`
}

// Project 是项目墙上的一个条目，可以指向项目主页、代码仓库或两者。
// Role/Period/Outcome 是「增密」字段：卡片上一行说清我做了什么、什么时候、
// 带来什么结果，访客不必点进仓库才知道分量。
type Project struct {
	Base
	Title    string   `gorm:"size:120;not null" json:"title"`
	Summary  string   `gorm:"size:300" json:"summary"`
	Role     string   `gorm:"size:64" json:"role"`
	Period   string   `gorm:"size:32" json:"period"`
	Outcome  string   `gorm:"size:200" json:"outcome"`
	URL      string   `gorm:"size:500" json:"url"`
	RepoURL  string   `gorm:"size:500" json:"repoURL"`
	CoverURL string   `gorm:"size:500" json:"coverURL"`
	Tags     []string `gorm:"type:text;serializer:json" json:"tags"`
	Visible  bool     `gorm:"not null" json:"visible"`
	Featured bool     `gorm:"not null;default:false" json:"featured"`
	// Status 只有 active / archived 两档（活跃项目与归档项目分开展示）。
	// 默认 active：老数据迁移后直接落进「在做」分组。
	Status string `gorm:"size:16;not null;default:active" json:"status"`
	Sort   int    `json:"sort"`
}

// TableName 返回项目数据表名。
func (Project) TableName() string { return "projects" }

// 外链作品频道：只做「卡片 + 外链跳转」，内容托管在别的域名（图解页在七牛）。
// 与 media_assets 的区别是这里没有文件、没有上传、没有 MIME 白名单；
// 与 Project 的区别是语义为「在别处发布的作品」，不是「我做的项目」。
