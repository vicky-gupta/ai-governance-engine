#!/usr/bin/env bash
# Prepares a fresh Ubuntu 24.04 server for the playground. Run it once,
# from the repository folder (Phase 5):
#
#   bash playground/scripts/setup-server.sh
#
# Safe to run again: every step checks whether it's already done.
set -euo pipefail

echo "== Installing Docker, Docker Compose and Git"
sudo apt-get update -q
sudo apt-get install -y -q docker.io docker-compose-v2 docker-buildx git unattended-upgrades
sudo systemctl enable --now docker
sudo usermod -aG docker "$USER" # use docker without sudo (after logging in again)

echo "== Limiting Docker's logs, so they can't fill the disk"
if [ ! -f /etc/docker/daemon.json ]; then
  echo '{"log-driver": "local", "log-opts": {"max-size": "10m", "max-file": "3"}}' |
    sudo tee /etc/docker/daemon.json >/dev/null
  sudo systemctl restart docker
fi

echo "== Adding 2 GB of swap (room for the language models and the build)"
if ! swapon --show | grep -q /swapfile; then
  sudo fallocate -l 2G /swapfile
  sudo chmod 600 /swapfile
  sudo mkswap /swapfile >/dev/null
  sudo swapon /swapfile
  grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab >/dev/null
fi

echo "== Turning on automatic security updates"
echo 'APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";' | sudo tee /etc/apt/apt.conf.d/20auto-upgrades >/dev/null

echo
echo "Done. Log out and back in, so 'docker' works without sudo."
