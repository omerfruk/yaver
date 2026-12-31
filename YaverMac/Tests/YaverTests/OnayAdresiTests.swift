import Testing
@testable import Yaver

struct OnayAdresiTests {
    @Test(arguments: [
        "https://login.tailscale.com/f/serve?node=ornek", "https://tailscale.com/", "HTTPS://Login.Tailscale.Com/f",
        "https://login.tailscale.com:443/f",
    ])
    func tailscaleAdresiGecer(adres: String) {
        #expect(OnayAdresi.dogrula(adres)?.absoluteString == adres)
    }

    @Test(arguments: [
        nil, "", "onay", "http://login.tailscale.com/f", "https://ornek.test/tailscale.com",
        "https://tailscale.com.ornek.test/", "https://sahtetailscale.com/", "https://tailscale.com@ornek.test/",
        "https://ornek.test\\@tailscale.com/", "https://biri:parola@login.tailscale.com/",
        "https://login.tailscale.com:8443/f", "file:///etc/hosts", "javascript:alert(1)", "https:///f",
        " https://login.tailscale.com/f",
    ])
    func digerleriReddedilir(adres: String?) {
        #expect(OnayAdresi.dogrula(adres) == nil)
    }
}
