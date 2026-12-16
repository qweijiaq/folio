package models

import "time"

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
	FolderID uint `gorm:"index" json:"-"`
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
