class Remotelink < Formula
  desc "Controlled remote computer access for AI"
  homepage "https://remotearc.app"
  version "0.9.8"
  conflicts_with "remotelink-go", because: "both install remotelink"

  on_macos do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.8/remotelink-v0.9.8-darwin-arm64", using: :nounzip
      sha256 "a45daec11b0bc1d61ad4ec73146468a25cc7086e4b5c7be43ba5d51d8a37969b"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.8/remotelink-v0.9.8-darwin-amd64", using: :nounzip
      sha256 "510663d898d0c823803db145cfcc52db62ba9a1f6c49afe2869c06afad5a6288"
    end
  end
  on_linux do
    on_arm do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.8/remotelink-v0.9.8-linux-arm64", using: :nounzip
      sha256 "7fa4e45f137e5f2ba9e63b8a74bdd97accca97e91189b9afef60bfc40b2c8afa"
    end
    on_intel do
      url "https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v0.9.8/remotelink-v0.9.8-linux-amd64", using: :nounzip
      sha256 "038fe0028e7c37296066143785cfb8e32649849f8767b2373b750902c5566353"
    end
  end

  def install
    bin.install Dir["remotelink-v*"].first => "remotelink"
    chmod 0755, bin/"remotelink"
  end

  test do
    assert_equal "0.9.8", shell_output("#{bin}/remotelink --version").strip
  end
end
