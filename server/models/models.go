package models

import "time"

const (
	KindArticle = "article"
	KindDoc     = "doc"
	// 资源型内容：与文章/文档共享 documents 表，但只在自己的列表页出现，
	// 不得漏进文章列表、知识库、搜索、RSS、首页卡片与 sitemap。
	KindFAQ     = "faq"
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

// ContentKinds 是所有允许写入 documents 表的 kind（含资源型内容）。
// 供 DocCreate/DocUpdate 的入参校验与「显式传了合法新 kind」的分支判断使用。
func ContentKinds() []string {
	return []string{KindArticle, KindDoc, KindFAQ, KindReading, KindReport}
}

// IsCoreKind 判断某个 kind 是否属于通用内容（文章/文档）。
func IsCoreKind(kind string) bool {
	return kind == KindArticle || kind == KindDoc
}

// IsContentKind 判断某个 kind 是否为 documents 表允许的内容类型。
func IsContentKind(kind string) bool {
	switch kind {
	case KindArticle, KindDoc, KindFAQ, KindReading, KindReport:
		return true
	}
	return false
}

// AskKinds 是进入站内 AI 问答语料的 documents.kind：覆盖全部内容型 kind。
// 早期只放 article/doc/faq，导致用户问「站里有没有书单/报告」时 AI 答没有——
// 实际内容是有的，只是没进语料。书单/报告本身偏主观，但它们作为「站内有什么」
// 的事实来源仍有价值：回答只引用原文摘要，不把评分/月报当客观事实断言。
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
	FavoriteCount int          `json:"favoriteCount"`
	PublishedAt   *time.Time   `json:"publishedAt"`
	// 文章增强（只对 article 生效，不引入新 kind）：
	// Runnable 允许正文里的 ```run:js 代码块渲染为可运行沙箱；
	// RunnableConfig 是 JSON 字符串（height/timeoutMs/allowConsole）。
	Runnable       bool   `gorm:"not null;default:false" json:"runnable"`
	RunnableConfig string `gorm:"size:500" json:"runnableConfig"`
	// LiveDoc 允许读者选中文本后就本文追问 AI；LiveDocScope 为 JSON（docID/maxChunks）。
	LiveDoc      bool   `gorm:"not null;default:false" json:"liveDoc"`
	LiveDocScope string `gorm:"size:500" json:"liveDocScope"`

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

func (Project) TableName() string { return "projects" }

// 外链作品频道：只做「卡片 + 外链跳转」，内容托管在别的域名（图解页在七牛）。
// 与 media_assets 的区别是这里没有文件、没有上传、没有 MIME 白名单；
// 与 Project 的区别是语义为「在别处发布的作品」，不是「我做的项目」。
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

func (Shout) TableName() string { return "shouts" }

// Erratum 是读者对某篇文章报告的错误。open 仅管理员可见；fixed 后对公众显示。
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

func (Collection) TableName() string { return "collections" }

type Like struct {
	Base
	UserID uint `gorm:"uniqueIndex:idx_like_user_doc" json:"userID"`
	DocID  uint `gorm:"uniqueIndex:idx_like_user_doc;index" json:"docID"`
}

type FavoriteFolder struct {
	Base
	UserID    uint   `gorm:"uniqueIndex:idx_folder_user_name" json:"userID"`
	Name      string `gorm:"size:32;uniqueIndex:idx_folder_user_name" json:"name"`
	IsDefault bool   `json:"isDefault"`
	Sort      int    `json:"sort"`
}

type Favorite struct {
	Base
	UserID   uint `gorm:"uniqueIndex:idx_fav_user_doc" json:"userID"`
	DocID    uint `gorm:"uniqueIndex:idx_fav_user_doc;index" json:"docID"`
	FolderID uint `gorm:"index" json:"folderID"`
}

// Comment 只有两级：ParentID 为空是根评论，否则指向根评论。
type Comment struct {
	Base
	DocID       uint   `gorm:"index;not null" json:"docID"`
	UserID      uint   `gorm:"index" json:"userID"`
	User        User   `gorm:"foreignKey:UserID" json:"user"`
	Content     string `gorm:"size:1000" json:"content"`
	ParentID    *uint  `gorm:"index" json:"parentID"`
	ReplyToName string `gorm:"size:32" json:"replyToName"`
	LikeCount   int    `json:"likeCount"`
	// Anchor 是段落级评论的稳定标识（heading id 或段落原文哈希）；空串表示文章级评论。
	Anchor string `gorm:"size:120;index" json:"anchor"`
	// Quote 是被评论段落的前若干字，≤200 字；仅展示用。
	Quote string `gorm:"size:400" json:"quote"`
}

type CommentLike struct {
	Base
	UserID    uint `gorm:"uniqueIndex:idx_clike_user_comment" json:"userID"`
	CommentID uint `gorm:"uniqueIndex:idx_clike_user_comment;index" json:"commentID"`
}

type Follow struct {
	Base
	FollowerID uint `gorm:"uniqueIndex:idx_follow" json:"followerID"`
	FolloweeID uint `gorm:"uniqueIndex:idx_follow;index" json:"followeeID"`
}

type Message struct {
	Base
	SenderID   uint       `gorm:"index;index:idx_message_pair,priority:1" json:"senderID"`
	ReceiverID uint       `gorm:"index;index:idx_message_pair,priority:2" json:"receiverID"`
	Type       string     `gorm:"size:16;default:text" json:"type"`
	Content    string     `gorm:"size:2000" json:"content"`
	ImageURL   string     `gorm:"size:512" json:"imageURL"`
	ReadAt     *time.Time `json:"readAt"`
}

// DocReference 记录正文里的 [[标题]] 引用，供反链查询按索引命中而不是全表 LIKE。
type DocReference struct {
	Base
	SourceID uint   `gorm:"index;not null" json:"sourceID"`
	Title    string `gorm:"size:200;index;not null" json:"title"`
}

type Notification struct {
	Base
	UserID  uint   `gorm:"index" json:"userID"` // 接收者
	ActorID uint   `gorm:"index" json:"actorID"`
	Actor   User   `gorm:"foreignKey:ActorID" json:"actor"`
	Type    string `gorm:"size:16" json:"type"`
	DocID   *uint  `json:"docID"`
	// CommentID 仅评论/提及通知写入：删评论时按它连带清理通知，避免点开已不存在的评论。
	CommentID *uint  `gorm:"index" json:"commentID"`
	DocKind   string `gorm:"size:16" json:"docKind"`
	DocTitle  string `gorm:"size:200" json:"docTitle"`
	Content   string `gorm:"size:300" json:"content"`
	Read      bool   `gorm:"index" json:"read"`
}

// Image 记录上传到本站的图片。文件本身存放在 UploadDir 下，
// 用内容哈希命名以达到天然的秒传与去重。
type Image struct {
	Base
	UserID   uint   `gorm:"index" json:"userID"`
	User     User   `gorm:"foreignKey:UserID" json:"user"`
	Filename string `gorm:"size:255" json:"filename"`
	Provider string `gorm:"size:16;index" json:"provider"`
	Path     string `gorm:"size:512" json:"-"`
	URL      string `gorm:"size:512" json:"-"`
	MIME     string `gorm:"size:64" json:"mime"`
	Size     int64  `json:"size"`
	Hash     string `gorm:"size:64;index" json:"-"`
}

// 媒体资源类型枚举（13 类，不得增删）。资源下载与 12 类媒体共用 media_assets 表，
// 用 AssetType 区分；每种类型有各自的 MIME 白名单与展示配置。
const (
	AssetImage       = "image"       // 图片作品集
	AssetPhoto       = "photo"       // 摄影集
	AssetGIF         = "gif"         // GIF 动图
	AssetInfographic = "infographic" // 信息图
	AssetWallpaper   = "wallpaper"   // 壁纸
	AssetIconPack    = "iconpack"    // 图标/素材包
	AssetSticker     = "sticker"     // 表情包/贴纸
	AssetColoring    = "coloring"    // 涂色页
	AssetVideo       = "video"       // 视频/演示录屏
	AssetAudio       = "audio"       // 音频/播客
	AssetSlides      = "slides"      // 幻灯片
	AssetEbook       = "ebook"       // 电子书/小册子
	AssetDownload    = "download"    // 资源下载

	MediaStatusPublished = "published"
	MediaStatusHidden    = "hidden"
)

// AssetTypes 返回全部合法媒体类型，供上传/列表校验。
func AssetTypes() []string {
	return []string{
		AssetImage, AssetPhoto, AssetGIF, AssetInfographic, AssetWallpaper,
		AssetIconPack, AssetSticker, AssetColoring, AssetVideo, AssetAudio,
		AssetSlides, AssetEbook, AssetDownload,
	}
}

// IsAssetType 判断某值是否为合法的媒体类型。
func IsAssetType(t string) bool {
	switch t {
	case AssetImage, AssetPhoto, AssetGIF, AssetInfographic, AssetWallpaper,
		AssetIconPack, AssetSticker, AssetColoring, AssetVideo, AssetAudio,
		AssetSlides, AssetEbook, AssetDownload:
		return true
	}
	return false
}

// MediaAsset 是路径 D 的统一媒体资源：文件 + 元数据。12 类媒体与资源下载共用此表，
// 不各建各的表。Extra 保存类型专属的 JSON 字符串（EXIF/章节/配色等），
// 之所以不用 map 是因为本项目的 serializer:json 对 map 支持未经测试，string 最稳。
type MediaAsset struct {
	Base
	AssetType     string   `gorm:"size:24;index;not null" json:"assetType"`
	Title         string   `gorm:"size:200;not null" json:"title"`
	Description   string   `gorm:"size:1000" json:"description"`
	FileURL       string   `gorm:"size:512;not null" json:"fileURL"`
	ThumbURL      string   `gorm:"size:512" json:"thumbURL"`
	MIMEType      string   `gorm:"size:64" json:"mimeType"`
	Size          int64    `json:"size"`
	Width         int      `json:"width"`
	Height        int      `json:"height"`
	Duration      int      `json:"duration"`  // 秒，video/audio
	PageCount     int      `json:"pageCount"` // slides/ebook
	Tags          []string `gorm:"type:text;serializer:json" json:"tags"`
	Extra         string   `gorm:"type:text" json:"extra"` // JSON 字符串：EXIF/配色/涂色参数
	Status        string   `gorm:"size:16;index;default:published" json:"status"`
	Sort          int      `json:"sort"`
	ViewCount     int      `json:"viewCount"`
	DownloadCount int      `json:"downloadCount"`
	// 落库与去重：Provider/Path/Hash 与 Image 表同口径，便于复用 storage.Manager。
	AuthorID uint   `gorm:"index" json:"authorID"`
	Provider string `gorm:"size:16;index" json:"provider"`
	Path     string `gorm:"size:512" json:"-"`
	Hash     string `gorm:"size:64;index" json:"-"`
}

func (MediaAsset) TableName() string { return "media_assets" }

// AIProviderKey 保存用户自己选择记忆的 AI Key，落库前加密。
type AIProviderKey struct {
	Base
	UserID   uint   `gorm:"uniqueIndex:idx_ai_key_user_provider;not null" json:"userID"`
	Provider string `gorm:"size:32;uniqueIndex:idx_ai_key_user_provider;not null" json:"provider"`
	Key      string `gorm:"size:1024" json:"-"`
}

func (AIProviderKey) TableName() string { return "ai_provider_keys" }

// AIFeedback 记录用户对 AI 回答是否有帮助的反馈，用于后续优化检索与提示词。
type AIFeedback struct {
	Base
	UserID   uint   `gorm:"index;not null" json:"userID"`
	Provider string `gorm:"size:32" json:"provider"`
	Model    string `gorm:"size:100" json:"model"`
	Question string `gorm:"size:500" json:"question"`
	Answer   string `gorm:"size:800" json:"answer"`
	Helpful  bool   `json:"helpful"`
}

func (AIFeedback) TableName() string { return "ai_feedback" }

// AISummarySetting 是超级管理员配置的 AI 摘要服务，单行记录，Key 加密保存。
type AISummarySetting struct {
	Base
	Provider string `gorm:"size:32" json:"provider"`
	Model    string `gorm:"size:100" json:"model"`
	APIKey   string `gorm:"size:1024" json:"-"`
	Enabled  bool   `gorm:"not null;default:false" json:"enabled"`
}

func (AISummarySetting) TableName() string { return "ai_summary_settings" }

// DocumentRevision 保存内容的历史版本，用于查看和回滚。
type DocumentRevision struct {
	Base
	DocID        uint       `gorm:"index;not null" json:"docID"`
	EditorID     uint       `json:"editorID"`
	EditorName   string     `gorm:"size:32" json:"editorName"`
	Title        string     `gorm:"size:200" json:"title"`
	Abstract     string     `gorm:"size:500" json:"abstract"`
	Content      string     `gorm:"type:longtext" json:"content"`
	Tags         []string   `gorm:"type:text;serializer:json" json:"tags"`
	Status       string     `gorm:"size:16" json:"status"`
	Private      bool       `json:"private"`
	SearchHidden bool       `json:"searchHidden"`
	PublishAt    *time.Time `json:"publishAt"`
	ParentID     *uint      `json:"parentID"`
	CategoryID   *uint      `json:"categoryID"`
	SeriesID     *uint      `json:"seriesID"`
	SeriesOrder  int        `json:"seriesOrder"`
	Pinned       bool       `json:"pinned"`
	OpenComment  bool       `json:"openComment"`
	Sort         int        `json:"sort"`
}

// InviteCode 是一次性注册邀请码，只有超级管理员可以创建。
type InviteCode struct {
	Base
	Code          string     `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Note          string     `gorm:"size:100" json:"note"`
	CreatedBy     uint       `json:"createdBy"`
	CreatedByName string     `gorm:"size:32" json:"createdByName"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	UsedBy        *uint      `json:"usedBy"`
	UsedAt        *time.Time `json:"usedAt"`
}

// DocDailyStat 按天聚合内容阅读量，用于后台数据看板。
type DocDailyStat struct {
	Base
	DocID uint   `gorm:"uniqueIndex:idx_doc_day;not null" json:"docID"`
	Day   string `gorm:"size:10;uniqueIndex:idx_doc_day;not null" json:"day"`
	Views int    `json:"views"`
}

// EmailCode 保存邮箱验证码。只存 HMAC 摘要，验证码用后即焚。
type EmailCode struct {
	Base
	Email      string     `gorm:"size:128;index;not null" json:"email"`
	Purpose    string     `gorm:"size:16;index;not null" json:"purpose"`
	CodeHash   string     `gorm:"size:64;not null" json:"-"`
	ExpiresAt  time.Time  `gorm:"index" json:"expiresAt"`
	Attempts   int        `json:"attempts"`
	ConsumedAt *time.Time `json:"consumedAt"`
	IP         string     `gorm:"size:64" json:"ip"`
}

// UserSetting 保存隐私、消息通知与主页样式偏好。
type UserSetting struct {
	Base
	UserID             uint   `gorm:"uniqueIndex;not null" json:"userID"`
	OpenFollow         bool   `json:"openFollow"`
	OpenFans           bool   `json:"openFans"`
	OpenPrivateChat    bool   `json:"openPrivateChat"`
	OpenCommentMessage bool   `json:"openCommentMessage"`
	OpenDiggMessage    bool   `json:"openDiggMessage"`
	OpenFollowMessage  bool   `gorm:"not null" json:"openFollowMessage"`
	OpenAccessMessage  bool   `gorm:"not null" json:"openAccessMessage"`
	EmailNotify        bool   `gorm:"not null;default:false" json:"emailNotify"`
	OpenCollect        bool   `json:"openCollect"`
	FeaturedDocID      *uint  `gorm:"index" json:"featuredDocID"`
	HomeStyle          string `gorm:"size:16" json:"homeStyle"`
	// 身份四字段：公开主页与关于页展示用的自我介绍，不含邮箱等联系方式。
	Title     string `gorm:"size:64" json:"title"`
	Company   string `gorm:"size:64" json:"company"`
	Location  string `gorm:"size:64" json:"location"`
	GithubURL string `gorm:"size:200" json:"githubURL"`
}

// AboutQAItem 是「关于我」里的一条问答。Link 只存站内路径（"/" 开头），
// 由 handler 清洗，渲染端直接当 RouterLink 的 to 用。
type AboutQAItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Link     string `json:"link"`
}

// AboutMilestone 是「关于我」时间线上的人工节点，与自动节点（站点上线、
// 第一篇文章）并存：At 是展示用字符串（"2021" 或 "2026-12"），不做日期解析。
type AboutMilestone struct {
	At    string `json:"at"`
	Title string `json:"title"`
	Note  string `json:"note"`
}

// SiteSetting 是单行站点设置，后台修改后立即生效。
type SiteSetting struct {
	Base
	SiteName      string `gorm:"size:64" json:"siteName"`
	SiteDesc      string `gorm:"size:255" json:"siteDesc"`
	SiteOwner     string `gorm:"size:64" json:"siteOwner"`
	AllowRegister bool   `json:"allowRegister"`
	LoginCaptcha  bool   `json:"loginCaptcha"`
	QQLogin       *bool  `json:"qqLogin"`
	ICPBeian      string `gorm:"size:64" json:"icpBeian"`
	PoliceBeian   string `gorm:"size:64" json:"policeBeian"`
	// 站主身份：关于页与首页身份行使用。OwnerSince 是开始写作的年份，0 表示按最早内容自动推断。
	OwnerBio     string `gorm:"size:500" json:"ownerBio"`
	OwnerGithub  string `gorm:"size:200" json:"ownerGithub"`
	OwnerEmail   string `gorm:"size:128" json:"ownerEmail"`
	OwnerTwitter string `gorm:"size:200" json:"ownerTwitter"`
	OwnerSince   int    `json:"ownerSince"`
	// 关于页强化字段：长介绍按空行分段、状态行是当前在做的一句话，
	// 问答 / 里程碑 / 此刻在做是 JSON 存 text 的切片（条数与长度在 handler 里拦成 400）。
	OwnerIntro      string           `gorm:"type:text" json:"ownerIntro"`
	OwnerStatus     string           `gorm:"size:200" json:"ownerStatus"`
	AboutQA         []AboutQAItem    `gorm:"type:text;serializer:json" json:"aboutQA"`
	AboutMilestones []AboutMilestone `gorm:"type:text;serializer:json" json:"aboutMilestones"`
	AboutNow        []string         `gorm:"type:text;serializer:json" json:"aboutNow"`
	// NowUpdated 是「此刻在做」的更新日期，形如 2026-12-04；留空表示未标注。
	NowUpdated string `gorm:"size:16" json:"nowUpdated"`
	// AboutSeeded 是「关于我草稿已写过」的一次性标记：只在种子逻辑里置 true，
	// 之后永不回填——否则作者清空问答与介绍后重启，草稿会自己长回来。
	AboutSeeded bool `gorm:"not null;default:false" json:"-"`
}

// StorageSetting 是单行图片存储设置。密钥加密后保存，接口不会回显。
type StorageSetting struct {
	Base
	Provider       string `gorm:"size:16" json:"provider"`
	QiniuAccessKey string `gorm:"size:512" json:"-"`
	QiniuSecretKey string `gorm:"size:512" json:"-"`
	QiniuBucket    string `gorm:"size:128" json:"qiniuBucket"`
	QiniuDomain    string `gorm:"size:255" json:"qiniuDomain"`
	QiniuRegion    string `gorm:"size:32" json:"qiniuRegion"`
	QiniuPrefix    string `gorm:"size:64" json:"qiniuPrefix"`
}

// GlobalNotice 是管理员发给全站用户的公告，展示在通知页顶部。
type GlobalNotice struct {
	Base
	Title         string `gorm:"size:120;not null" json:"title"`
	Content       string `gorm:"size:1000" json:"content"`
	Link          string `gorm:"size:255" json:"link"`
	CreatedBy     uint   `json:"createdBy"`
	CreatedByName string `gorm:"size:32" json:"createdByName"`
}

// NoticeRead 记录某个用户读过某条全站公告。
type NoticeRead struct {
	Base
	NoticeID uint `gorm:"uniqueIndex:idx_notice_read" json:"noticeID"`
	UserID   uint `gorm:"uniqueIndex:idx_notice_read" json:"userID"`
}

// OperationLog 记录登录、内容与后台管理动作，供超级管理员审计。
type OperationLog struct {
	Base
	UserID     uint   `gorm:"index" json:"userID"`
	Username   string `gorm:"size:32;index" json:"username"`
	Action     string `gorm:"size:32;index;not null" json:"action"`
	TargetType string `gorm:"size:32" json:"targetType"`
	TargetID   uint   `json:"targetID"`
	Detail     string `gorm:"size:500" json:"detail"`
	IP         string `gorm:"size:64" json:"ip"`
	UserAgent  string `gorm:"size:255" json:"userAgent"`
}

// DocAccessRequest 是读者对私密文档（或私密范围内的子文档）发起的阅读申请。
// DocID 指向该文档最近的私密祖先（含自身），即就近的私密阻塞点；
// 审批仅覆盖该节点自身子树中无更内层私密阻塞点的部分，
// 链上每个他人私密节点都需各自的已批准申请，逐级放行。
type DocAccessRequest struct {
	Base
	DocID       uint       `gorm:"uniqueIndex:idx_access_doc_user;not null;index" json:"docID"`
	Doc         Document   `gorm:"foreignKey:DocID" json:"doc"`
	RequesterID uint       `gorm:"uniqueIndex:idx_access_doc_user;not null;index" json:"requesterID"`
	Requester   User       `gorm:"foreignKey:RequesterID" json:"requester"`
	OwnerID     uint       `gorm:"index" json:"ownerID"`
	Status      string     `gorm:"size:16;index;default:pending" json:"status"`
	Note        string     `gorm:"size:300" json:"note"`
	HandledAt   *time.Time `json:"handledAt"`
}

// ViewHistory 记录登录用户最近打开过的内容，用于「浏览历史」。
type ViewHistory struct {
	Base
	UserID uint `gorm:"uniqueIndex:idx_history_user_doc" json:"userID"`
	DocID  uint `gorm:"uniqueIndex:idx_history_user_doc;index" json:"docID"`
}
