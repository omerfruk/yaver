import Foundation
import IOKit.ps
import IOKit.pwr_mgt

/// Güç kaynağı ve sistemin uykusunu engelleyen beyan. Testler gerçek beyan bırakmasın diye
/// protokolün arkasındadır.
@MainActor
protocol GucSistemi: AnyObject {
    /// Bilinmiyorsa `false`: pilde uyanık tutmak, prizde uyutmaktan kötüdür.
    var prizde: Bool { get }
    /// Güç kaynağı değişince çağırır. Yalnızca bir kez kurulur.
    func izle(_ degisti: @escaping @MainActor () -> Void)
    /// - Returns: Beyanın kimliği; alınamadıysa `nil`.
    func beyanAl(_ ad: String) -> UInt32?
    func beyanBirak(_ kimlik: UInt32)
}

final class MacGucu: GucSistemi {
    private var degisti: @MainActor () -> Void = {}
    private var kaynak: CFRunLoopSource?

    var prizde: Bool {
        guard let bilgi = IOPSCopyPowerSourcesInfo()?.takeRetainedValue(),
              let tur = IOPSGetProvidingPowerSourceType(bilgi)?.takeUnretainedValue()
        else { return false }
        return tur as String == kIOPSACPowerValue
    }

    func izle(_ degisti: @escaping @MainActor () -> Void) {
        self.degisti = degisti
        guard kaynak == nil else { return }
        // Bu bildirim yalnızca kaynak değişince gelir; öbürü pilin her yüzdesinde uyandırırdı.
        // Nesne uygulamayla birlikte yaşar, bu yüzden sahiplenilmeden verilir.
        kaynak = IOPSCreateLimitedPowerNotification({ baglam in
            guard let baglam else { return }
            // Kaynak ana döngüye eklendiği için çağrı ana iş parçacığındadır.
            MainActor.assumeIsolated { Unmanaged<MacGucu>.fromOpaque(baglam).takeUnretainedValue().degisti() }
        }, Unmanaged.passUnretained(self).toOpaque())?.takeRetainedValue()
        guard let kaynak else {
            Kayit.uygulama.error("Güç kaynağı izlenemiyor")
            return
        }
        CFRunLoopAddSource(CFRunLoopGetMain(), kaynak, .commonModes)
    }

    func beyanAl(_ ad: String) -> UInt32? {
        var kimlik = IOPMAssertionID(0)
        // Ekranın kapanmasına karışmaz, yalnızca sistemin boşta uyumasını engeller.
        let sonuc = IOPMAssertionCreateWithName(
            kIOPMAssertPreventUserIdleSystemSleep as CFString, IOPMAssertionLevel(kIOPMAssertionLevelOn), ad as CFString,
            &kimlik)
        guard sonuc == kIOReturnSuccess else {
            Kayit.uygulama.error("Uyanık tutma beyanı alınamadı: \(sonuc)")
            return nil
        }
        return kimlik
    }

    func beyanBirak(_ kimlik: UInt32) {
        let sonuc = IOPMAssertionRelease(kimlik)
        if sonuc != kIOReturnSuccess { Kayit.uygulama.error("Uyanık tutma beyanı bırakılamadı: \(sonuc)") }
    }
}
