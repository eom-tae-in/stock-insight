locals {
  subnet_cidr = "10.0.0.0/24"

  # 무료 한도(합계 2 OCPU, 12GB, 디스크 200GB)를 반씩 쓴다(ADR-0017).
  servers = {
    main   = { role = "server", ip = "10.0.0.10", reboot = "19:30" }
    worker = { role = "agent", ip = "10.0.0.11", reboot = "20:30" }
  }

  # k3s 버전은 k3d와 한곳에서 관리한다. 이미지 이름의 v1.2.3-k3s1을 v1.2.3+k3s1로 바꾼다.
  k3d_image   = yamldecode(file("${path.module}/../../../deploy/k3d.yaml")).image
  k3s_version = replace(split(":", local.k3d_image)[1], "-k3s", "+k3s")
}

data "oci_identity_availability_domains" "main" {
  compartment_id = var.compartment_id
}

data "oci_core_images" "ubuntu" {
  compartment_id           = var.compartment_id
  operating_system         = "Canonical Ubuntu"
  operating_system_version = "24.04"
  shape                    = "VM.Standard.A1.Flex"
  sort_by                  = "TIMECREATED"
  sort_order               = "DESC"
}

resource "random_password" "server_token" {
  length  = 48
  special = false
}

resource "random_password" "agent_token" {
  length  = 48
  special = false
}

resource "oci_core_instance" "server" {
  for_each = local.servers

  # 서울 리전은 가용 영역이 하나다.
  availability_domain = data.oci_identity_availability_domains.main.availability_domains[0].name
  compartment_id      = var.compartment_id
  display_name        = "stock-insight-${each.key}"
  shape               = "VM.Standard.A1.Flex"

  shape_config {
    ocpus         = 1
    memory_in_gbs = 6
  }

  source_details {
    source_type             = "image"
    source_id               = data.oci_core_images.ubuntu.images[0].id
    boot_volume_size_in_gbs = 100
  }

  create_vnic_details {
    subnet_id        = oci_core_subnet.main.id
    private_ip       = each.value.ip
    assign_public_ip = true
  }

  instance_options {
    are_legacy_imds_endpoints_disabled = true
  }

  metadata = {
    ssh_authorized_keys = var.ssh_public_key
    user_data = base64encode(templatefile("${path.module}/cloud-init.yaml.tftpl", {
      name         = "stock-insight-${each.key}"
      role         = each.value.role
      ip           = each.value.ip
      main_ip      = local.servers.main.ip
      reboot       = each.value.reboot
      k3s_version  = local.k3s_version
      server_token = random_password.server_token.result
      agent_token  = random_password.agent_token.result
    }))
  }

  lifecycle {
    # DB가 이 서버의 디스크에 있다. 새 우분투 이미지가 나오거나 처음 켤 때의 설정을 고쳤다고 다시 만들지 않는다.
    prevent_destroy = var.protect
    ignore_changes  = [source_details[0].source_id, metadata]
  }
}
