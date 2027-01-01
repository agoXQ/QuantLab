package server

import (
	"testing"

	"github.com/agoXQ/QuantLab/app/community/testfixture"
	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/pb"
)

func TestBoardNames(t *testing.T) {
	db := testfixture.ReactionDB(t)
	if _, err := db.Exec(`CREATE TABLE app_user(id bigint PRIMARY KEY,nickname text,username text,avatar text,status int);
 INSERT INTO app_user VALUES(1,' 同名 ','甲',null,1),(2,' ','同名','a',1),(3,'不可用','乙','b',4)`); err != nil {
		t.Fatal(err)
	}
	s := NewUserServiceServer(&svc.ServiceContext{DB: db})
	req := &pb.AuthorIDs{UserIds: []int64{1, 2, 3, 99}}
	v, err := s.BatchPublicAuthors(t.Context(), req)
	if err != nil || len(v.Items) != 2 || v.Items[0].Name != "同名" || v.Items[1].Name != "同名" || v.Items[0].UserId == v.Items[1].UserId {
		t.Fatal(v, err)
	}
	if _, err = db.Exec("UPDATE app_user SET nickname='新名' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	req.UserIds = []int64{1}
	v, err = s.BatchPublicAuthors(t.Context(), req)
	if err != nil || v.Items[0].Name != "新名" {
		t.Fatal(v, err)
	}
}
