package asset

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/internal/service/asset/diskops"
)

func (s *HostService) RegisterDiskOps(group *gin.RouterGroup) {
	diskops.New(func(ctx context.Context, id uint) (diskops.Input, diskops.Login, error) {
		host, e := s.hostUseCase.GetByID(ctx, id)
		if e != nil || host == nil || host.CredentialID == 0 {
			return diskops.Input{}, diskops.Login{}, errors.New("资产无 SSH 凭据，请先绑定凭据或手动添加")
		}
		cred, e := s.credentialUseCase.GetByIDDecrypted(ctx, host.CredentialID)
		if e != nil || cred == nil {
			return diskops.Input{}, diskops.Login{}, errors.New("资产凭据不可用")
		}
		user := host.SSHUser
		if user == "" {
			user = cred.Username
		}
		return diskops.Input{IP: host.IP, EIP: host.EIP, Port: host.Port}, diskops.Login{User: user, Password: cred.Password, Key: cred.PrivateKey, Passphrase: cred.Passphrase}, nil
	}).Register(group)
}
