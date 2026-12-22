class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.7"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-darwin-arm64", using: :nounzip
      sha256 "6609496ecd529596163ba5ef4429380edbd849b8266d963b41c3846dbcb308bd"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-darwin-amd64", using: :nounzip
      sha256 "1eb6fd2b0648dafc4b6e0388f822319ecda6c886b4ddc4af5f3188ba942487a4"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-linux-arm64", using: :nounzip
      sha256 "27902cc5d448cbba6176f65a0ec0241099d2df25a4114a42b7415ac05dbb4b33"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.7/remotelink-v0.9.7-linux-amd64", using: :nounzip
      sha256 "1a25925a4d9f8f8f56a2ee7404fcf40e20a7fe8a9d80514aa1c86d0bcfbe495e"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.7", shell_output("#{bin}/remotelink --version").strip
  end
end
