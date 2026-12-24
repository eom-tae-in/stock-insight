# ADR-0035. 서버는 포트를 열지 않고 Cloudflare 터널로 요청을 받는다

- 상태: 확정. 이 문서의 세부는 구현하면서 정했다(위임, 사용자 확인 전)
- 결정: 2026-12-25
- 관련: [ADR-0017](./0017-hosting.md), [ADR-0018](./0018-gitops-and-secrets.md), [ADR-0034](./0034-deployment-details.md)

## 배경

Oracle 서버 두 대에 k3s를 올리고 DNS와 TLS는 Cloudflare를 쓰기로 했다([ADR-0017](./0017-hosting.md)). 요청이 Cloudflare에서 서버까지 어떻게 오는지, 서버를 어떻게 처음 설정하는지는 정하지 않았다. 6-A를 만들며 정한 것을 이 문서에 모은다.

## 결정

**들어오는 길**

- 서버 안의 `cloudflared`가 Cloudflare로 먼저 연결하고, 요청은 그 연결로 들어온다(Cloudflare Tunnel). 서버의 80과 443은 열지 않는다. 인증서는 Cloudflare가 만들고 갱신한다.
- `cloudflared`는 k3s에 든 Traefik에 넘기고, 어떤 주소를 어느 서비스로 보낼지는 지금처럼 Ingress가 정한다.
- HTTP로 온 요청은 HTTPS로 보내고 TLS 1.2부터 받는다.

**서버**

- 밖에서는 정한 주소의 SSH만 들어온다. k3s 관리 포트는 SSH로 이어서 쓴다.
- 서버의 메타데이터에는 처음 설정할 때 쓴 k3s 토큰이 남는다. 파드가 읽지 못하게 막는다.
- k3s 버전은 `deploy/k3d.yaml` 한 곳에만 적는다. 검사한 버전과 운영 버전이 같아진다.
- 보안 업데이트는 자동으로 깔고, 재시작이 필요하면 한국 시간 새벽 4시 30분과 5시 30분에 한 대씩 다시 켠다. DB가 한 대이므로 그동안 몇 분 멈춘다.

**상태 파일과 열쇠**

- OpenTofu의 상태 파일은 R2에 두고, 올리기 전에 암호화한다. 암호화하지 않으면 저장되지 않는다.
- Sealed Secrets의 열쇠는 자동으로 새로 만들지 않는다. 기본값은 30일마다 새로 만들고 그때마다 백업해야 하는데, 혼자 운영하면서 한 번 빠뜨리면 그 뒤에 잠근 비밀값을 되살릴 수 없다. 열쇠가 샜을 때만 손으로 바꾼다.

## 이유

- 포트를 열면 Cloudflare를 거치지 않고 서버로 바로 오는 요청을 따로 막아야 한다. Cloudflare의 주소 목록을 방화벽에 넣고 바뀔 때마다 고쳐야 한다. 터널은 그럴 일이 없다.

## 고르지 않은 것

- 포트를 열고 Cloudflare Origin 인증서 쓰기: 위의 주소 목록과 인증서 열쇠를 관리해야 한다
- cert-manager와 Let's Encrypt: Cloudflare 뒤에서는 인증서가 하나 더 생길 뿐이고 메모리를 더 쓴다
- OCI 로드 밸런서: 서버가 두 대뿐이고 터널이 같은 일을 한다

## 결과와 주의할 점

- Cloudflare가 멈추면 사이트도 멈춘다. DNS도 Cloudflare라 터널을 쓰지 않아도 같다.
- 브라우저와 Cloudflare 사이의 암호화는 Cloudflare에서 풀린다. Cloudflare는 요청 내용을 볼 수 있다.
- 무료 서버는 7일 동안 CPU, 네트워크, 메모리를 모두 20%보다 적게 쓰면 [Oracle이 거둬 갈 수 있다](https://docs.oracle.com/en-us/iaas/Content/FreeTier/resourceref.htm). k3d에서 잰 메모리는 두 대 합계 약 28%지만 서버마다는 다를 수 있어, 만든 뒤 확인한다.
- 실제 계정으로는 아직 만들지 않았다.
