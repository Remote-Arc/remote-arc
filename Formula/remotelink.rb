class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.6"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.6/remotelink-v0.9.6-darwin-arm64", using: :nounzip
      sha256 "07e0927322316dfaee3674823d110f12279cd697533c6b08f42fb54a876b38f4"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.6/remotelink-v0.9.6-darwin-amd64", using: :nounzip
      sha256 "4b9beb9480b32cca3478e0802433947f30451696d42d0ac6c41b4e591d8e8245"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.6/remotelink-v0.9.6-linux-arm64", using: :nounzip
      sha256 "3eaead31f683491b400bcf8a6a99cba947ff59d51cc9cc8d6a2b46457c9f0e3d"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.6/remotelink-v0.9.6-linux-amd64", using: :nounzip
      sha256 "56e4616d52ff7d8eb6075fb70ba9aaf4127382827747405de1ecb7be6303f405"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.6", shell_output("#{bin}/remotelink --version").strip
  end
end
