package design.halleluja.knightloader.applock

import android.annotation.TargetApi
import android.app.Activity
import android.app.KeyguardManager
import android.graphics.Color
import android.hardware.biometrics.BiometricManager.Authenticators
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.os.SystemClock
import android.view.WindowManager
import expo.modules.kotlin.Promise
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * The phone's own screen lock as the app lock. Android's own dialogs cover PIN,
 * pattern, password, fingerprint and face without a biometric library.
 */
class AppLockModule : Module() {
  private var pending: Promise? = null
  private val cover = ReturnCover { appContext.currentActivity }

  override fun definition() = ModuleDefinition {
    Name("KnightAppLock")

    Events(REFUSED)

    // isKeyguardSecure would also accept a lock that is only a swipe.
    Function("hasDeviceLock") {
      keyguard()?.isDeviceSecure ?: false
    }

    AsyncFunction("confirm") { title: String, detail: String, promise: Promise ->
      val activity = appContext.currentActivity
      val keyguard = keyguard()
      if (activity == null || keyguard == null || !keyguard.isDeviceSecure) {
        promise.reject("lock", "there is no screen lock to ask for", null)
        return@AsyncFunction
      }
      // A second ask settles the first, which would otherwise never resolve.
      pending?.reject("lock", "another unlock was already being asked for", null)
      pending = promise
      if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        activity.runOnUiThread { prompt(activity, title, detail, promise) }
        return@AsyncFunction
      }
      @Suppress("DEPRECATION")
      val intent = keyguard.createConfirmDeviceCredentialIntent(title, detail)
      if (intent == null) {
        pending = null
        promise.reject("lock", "this phone will not ask for its own lock", null)
        return@AsyncFunction
      }
      try {
        activity.startActivityForResult(intent, REQUEST)
      } catch (e: Exception) {
        pending = null
        promise.reject("lock", e.message ?: "could not ask for the lock", e)
      }
    }

    Function("hideContent") { on: Boolean ->
      val activity = appContext.currentActivity ?: return@Function
      activity.runOnUiThread {
        if (on) {
          activity.window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        } else {
          activity.window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
      }
    }

    Function("elapsed") {
      SystemClock.elapsedRealtime().toDouble()
    }

    Function("coverAfter") { ms: Double, colour: String ->
      cover.arm(ms.toLong(), Color.parseColor(colour))
    }

    Function("uncover") {
      cover.takeOff()
    }

    OnActivityEntersBackground { cover.left() }

    OnActivityEntersForeground { cover.back() }

    OnActivityResult { _: Activity, payload ->
      if (payload.requestCode != REQUEST) return@OnActivityResult
      val waiting = pending ?: return@OnActivityResult
      pending = null
      waiting.resolve(payload.resultCode == Activity.RESULT_OK)
    }
  }

  /**
   * The dialog from Android 11 on. It says when a finger or a face is not the
   * owner's, which the device credential screen keeps to itself.
   */
  @TargetApi(Build.VERSION_CODES.R)
  private fun prompt(activity: Activity, title: String, detail: String, promise: Promise) {
    fun settle(given: Boolean) {
      if (pending !== promise) return
      pending = null
      promise.resolve(given)
    }
    BiometricPrompt.Builder(activity)
      .setTitle(title)
      .setDescription(detail)
      .setAllowedAuthenticators(Authenticators.BIOMETRIC_WEAK or Authenticators.DEVICE_CREDENTIAL)
      .build()
      .authenticate(
        CancellationSignal(),
        activity.mainExecutor,
        object : BiometricPrompt.AuthenticationCallback() {
          override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) = settle(true)

          override fun onAuthenticationError(code: Int, message: CharSequence) = settle(false)

          override fun onAuthenticationFailed() = sendEvent(REFUSED)
        },
      )
  }

  private fun keyguard() = appContext.reactContext?.getSystemService(KeyguardManager::class.java)

  private companion object {
    const val REQUEST = 8423
    const val REFUSED = "onRefused"
  }
}
