# 운영 서버 만들기

Oracle 서버 두 대, k3s, 도메인 연결, 백업 버킷을 [OpenTofu](https://opentofu.org) 1.13으로 만든다. 정한 이유는 [ADR-0035](../../docs/adr/0035-server-details.md)에 있다.

**지금 되는 것:** 가짜 공급자로 계획을 만드는 자동 검사가 통과한다. **실제 계정으로는 아직 한 번도 만들지 않았다.** 서버를 만들고 DNS를 바꾸는 `tofu apply`는 사용자의 승인을 받고 실행한다(ADR-0017).

| 위치                           | 내용                                                     |
| ------------------------------ | -------------------------------------------------------- |
| `server/network.tf`            | 네트워크. 밖에서는 정한 주소의 SSH만 들어온다            |
| `server/servers.tf`            | 서버 두 대. k3s 버전은 `deploy/k3d.yaml`에서 읽는다      |
| `server/cloud-init.yaml.tftpl` | 서버를 처음 켤 때 방화벽을 맞추고 k3s를 설치한다         |
| `server/cloudflare.tf`         | HTTPS 터널, DNS, 백업 버킷                               |
| `server/tests/`                | 무료 한도, 열린 포트, k3s 설정을 계정 없이 확인하는 검사 |

## 검사

```bash
cd infra/tofu/server
export TF_VAR_state_passphrase=only-for-this-test-0000
tofu init -backend=false && tofu validate && tofu test
```

## 처음 만드는 순서

### 1. 계정에서 준비할 것

1. **Oracle Cloud:** 홈 리전을 서울(`ap-seoul-1`)로 가입한다. [CLI를 설치하고](https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/cliinstall.htm) `oci setup config`로 만든 공개 열쇠를 콘솔의 내 프로필 → API keys에 넣는다.
2. **Cloudflare:** Registrar에서 도메인을 산다. 산 도메인은 바로 이 계정의 DNS에 들어간다.
3. **Cloudflare API 토큰:** My Profile → API Tokens에서 만든다. 권한은 Account의 Cloudflare Tunnel 편집과 Workers R2 Storage 편집, Zone의 Zone 읽기, DNS 편집, Zone Settings 편집이다.
4. **상태 파일을 둘 곳:** R2에 `stock-insight-tofu` 버킷을 손으로 만들고, 그 버킷만 읽고 쓰는 R2 API 토큰을 만든다. OpenTofu가 자기 상태 파일을 둘 곳을 스스로 만들 수는 없다.

### 2. 값 적기

`infra/tofu/server/terraform.tfvars`에 적는다. 이 파일은 커밋되지 않는다.

```hcl
compartment_id        = "ocid1.tenancy.oc1..."
ssh_public_key        = "ssh-ed25519 ..."
admin_cidr            = "203.0.113.7/32" # 내 공인 IP
cloudflare_account_id = "..."
domain                = "example.com"
```

비밀값은 환경 변수로 준다.

```bash
export CLOUDFLARE_API_TOKEN=...      # 1의 3
export AWS_ACCESS_KEY_ID=...         # 1의 4
export AWS_SECRET_ACCESS_KEY=...     # 1의 4
export TF_VAR_state_passphrase=...   # openssl rand -hex 24. 비밀번호 관리자에 둔다
```

### 3. 만들기

```bash
tofu init
tofu plan -out=server.tfplan   # 만들 것을 읽어 본다
tofu apply server.tfplan
```

- `Out of host capacity`가 나오면 서울에 무료 서버 자리가 없는 것이다. 만들어진 것은 그대로 두고 나중에 다시 실행한다. 계속 안 되면 유료 전환을 정해야 한다(ADR-0017).
- 서버가 켜지고 k3s가 깔릴 때까지 몇 분 걸린다. `ssh ubuntu@<주소> cloud-init status --wait`로 끝난 것을 본다.

### 4. 접속하기

k3s의 관리 포트는 밖에 열지 않는다. SSH로 이어서 쓴다.

```bash
ssh ubuntu@<main 주소> sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/stock-insight.yaml
chmod 600 ~/.kube/stock-insight.yaml
ssh -N -L 6443:127.0.0.1:6443 ubuntu@<main 주소> &
KUBECONFIG=~/.kube/stock-insight.yaml kubectl get nodes   # 두 대가 Ready
```

그다음은 [배포 설정](../../deploy/README.md)의 "운영 서버에 처음 올리기"를 따른다.

## 고칠 때

- 내 IP가 바뀌면 `admin_cidr`를 고쳐 다시 적용한다.
- 서버와 백업 버킷은 지우지 못하게 막아 두었다. DB가 서버의 디스크에 있다.
- `cloud-init.yaml.tftpl`을 고쳐도 이미 있는 서버에는 반영되지 않는다. 처음 켤 때만 실행된다.
- k3s 버전을 올릴 때는 `deploy/k3d.yaml`을 고쳐 자동 검사를 통과한 뒤, 서버에서 `INSTALL_K3S_VERSION=<버전> INSTALL_K3S_EXEC=<server 또는 agent> sh /opt/k3s-install.sh`를 `main`부터 한 대씩 실행한다.
