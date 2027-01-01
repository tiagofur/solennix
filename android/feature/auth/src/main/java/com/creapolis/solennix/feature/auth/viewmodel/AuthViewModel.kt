package com.creapolis.solennix.feature.auth.viewmodel

import android.content.Context
import androidx.annotation.StringRes
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.core.model.ApiError
import com.creapolis.solennix.core.model.AuthResponse
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.model.extensions.isValidEmail
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.post
import com.creapolis.solennix.core.network.put
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.network.appLanguage
import com.creapolis.solennix.core.network.SolennixException
import com.creapolis.solennix.core.network.runCatchingApi
import com.creapolis.solennix.core.network.toApiError
import com.creapolis.solennix.feature.auth.R
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import javax.inject.Inject

@HiltViewModel
class AuthViewModel @Inject constructor(
    @ApplicationContext private val appContext: Context,
    val authManager: AuthManager,
    private val apiService: ApiService
) : ViewModel() {

    private fun tr(@StringRes id: Int, vararg args: Any): String = appContext.getString(id, *args)

    val authState: StateFlow<AuthManager.AuthState> = authManager.authState

    private val _loginSuccess = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val loginSuccess: SharedFlow<Unit> = _loginSuccess.asSharedFlow()

    // UI State
    var isLoading by mutableStateOf(false)
    var errorMessage by mutableStateOf<String?>(null)
    var verificationNotice by mutableStateOf<String?>(null)
    var verificationEmail by mutableStateOf("")

    // Unlock request for a blocked account (#367)
    var unlockRequestToken by mutableStateOf<String?>(null)
        private set
    var unlockReason by mutableStateOf("")
    var isSubmittingUnlock by mutableStateOf(false)
        private set
    var unlockError by mutableStateOf<String?>(null)
        private set
    var unlockOutcome by mutableStateOf<UnlockOutcome?>(null)
        private set
    val unlockReasonLength: Int get() = unlockReason.trim().length
    val isUnlockReasonValid: Boolean
        get() = unlockReasonLength in UNLOCK_REASON_MIN..UNLOCK_REASON_MAX

    /**
     * Forces a re-evaluation of auth state by calling restoreSession.
     * Used as a safety net when the login success event fires,
     * ensuring MainNavHost picks up the Authenticated state.
     */
    fun refreshAuthState() {
        viewModelScope.launch {
            authManager.restoreSession()
        }
    }

    // Login
    var loginEmail by mutableStateOf("")
    var loginPassword by mutableStateOf("")
    val isLoginValid: Boolean get() = loginEmail.isValidEmail() && loginPassword.isNotBlank()

    fun login() {
        if (!isLoginValid) return
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            verificationNotice = null
            resetUnlockRequest()
            try {
                val normalizedEmail = loginEmail.trim().lowercase()
                // No runCatchingApi: it would turn the 403 below into a generic "no permission".
                val response: AuthResponse = apiService.post<AuthResponse>(
                    Endpoints.LOGIN,
                    mapOf("email" to normalizedEmail, "password" to loginPassword)
                )
                openSession(response)
                _loginSuccess.tryEmit(Unit)
            } catch (e: SolennixException.Server) {
                if (e.code == 403) {
                    verificationEmail = loginEmail.trim().lowercase()
                    verificationNotice = if (e.message.isNullOrBlank()) {
                        tr(R.string.auth_verification_required_notice)
                    } else {
                        e.message.orEmpty()
                    }
                    errorMessage = null
                } else {
                    errorMessage = e.toApiError().userMessage(appContext = appContext, context = ErrorContext.LOGIN)
                }
            } catch (e: ApiError) {
                handleSignInError(e, ErrorContext.LOGIN)
            } catch (e: Exception) {
                handleSignInError(e.toApiError(), ErrorContext.LOGIN)
            } finally {
                isLoading = false
            }
        }
    }

    // Register
    var registerName by mutableStateOf("")
    var registerEmail by mutableStateOf("")
    var registerPassword by mutableStateOf("")
    var registerConfirmPassword by mutableStateOf("")
    // Símbolo = no alfanumérico y no espacio (servidor: unicode Punct|Symbol; ver #1348).
    private val passwordComplexityRegex = Regex("^(?=.*[a-z])(?=.*[A-Z])(?=.*\\d)(?=.*[^A-Za-z0-9\\s]).{8,}$")

    val isRegisterValid: Boolean get() = registerName.length >= 2 &&
            registerEmail.isValidEmail() &&
            passwordComplexityRegex.matches(registerPassword) &&
            registerPassword == registerConfirmPassword

    /** The rule turns into an error once the user moves on to the confirmation. */
    val isRegisterPasswordRejected: Boolean get() = registerConfirmPassword.isNotEmpty() &&
            !passwordComplexityRegex.matches(registerPassword)

    val isRegisterPasswordMismatch: Boolean get() = registerConfirmPassword.isNotEmpty() &&
            registerPassword != registerConfirmPassword

    fun register() {
        if (!isRegisterValid) return
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            verificationNotice = null
            try {
                val normalizedEmail = registerEmail.trim().lowercase()
                val response: RegisterResponse = runCatchingApi {
                    apiService.post<RegisterResponse>(
                        Endpoints.REGISTER,
                        mapOf(
                            "name" to registerName.trim(),
                            "email" to normalizedEmail,
                            "password" to registerPassword,
                            "preferred_language" to appLanguage()
                        )
                    )
                }
                verificationEmail = normalizedEmail
                loginEmail = verificationEmail
                verificationNotice = response.message?.takeIf { it.isNotBlank() }
                    ?: tr(R.string.auth_verification_required_notice)
            } catch (e: ApiError) {
                errorMessage = e.userMessage(appContext = appContext, context = ErrorContext.REGISTER)
            } finally {
                isLoading = false
            }
        }
    }

    fun resendVerificationEmail() {
        val email = verificationEmail.trim().lowercase()
        if (!email.isValidEmail()) {
            errorMessage = tr(R.string.auth_verification_resend_requires_email)
            return
        }

        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            try {
                runCatchingApi {
                    apiService.post<Unit>(Endpoints.VERIFY_EMAIL_RESEND, mapOf("email" to email))
                }
                verificationNotice = tr(R.string.auth_verification_resent)
            } catch (e: ApiError) {
                errorMessage = e.userMessage(appContext = appContext, context = ErrorContext.LOGIN)
            } finally {
                isLoading = false
            }
        }
    }

    // Forgot
    var forgotEmail by mutableStateOf("")
    var forgotSuccess by mutableStateOf(false)

    fun forgotPassword() {
        if (!forgotEmail.isValidEmail()) return
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            try {
                val normalizedEmail = forgotEmail.trim().lowercase()
                runCatchingApi {
                    apiService.post<Unit>(Endpoints.FORGOT_PASSWORD, mapOf("email" to normalizedEmail))
                }
                forgotSuccess = true
            } catch (e: ApiError) {
                errorMessage = e.userMessage(appContext = appContext, context = ErrorContext.FORGOT_PASSWORD)
            } finally {
                isLoading = false
            }
        }
    }

    // Reset
    var resetToken by mutableStateOf("")
    var newPassword by mutableStateOf("")
    var confirmNewPassword by mutableStateOf("")
    var resetSuccess by mutableStateOf(false)

    val isResetValid: Boolean
        get() = passwordComplexityRegex.matches(newPassword) && newPassword == confirmNewPassword

    // Team invite accept
    var teamInvitePassword by mutableStateOf("")
    var teamInviteConfirmPassword by mutableStateOf("")
    var teamInviteSuccess by mutableStateOf(false)

    val isTeamInviteValid: Boolean
        get() = passwordComplexityRegex.matches(teamInvitePassword) &&
            teamInvitePassword == teamInviteConfirmPassword

    fun resetPassword() {
        if (!isResetValid) return
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            try {
                runCatchingApi {
                    apiService.post<Unit>(
                        Endpoints.RESET_PASSWORD,
                        mapOf("token" to resetToken, "new_password" to newPassword)
                    )
                }
                resetSuccess = true
            } catch (e: ApiError) {
                errorMessage = e.userMessage(appContext = appContext, context = ErrorContext.RESET_PASSWORD)
            } finally {
                isLoading = false
            }
        }
    }

    fun acceptTeamInvite(token: String) {
        if (!passwordComplexityRegex.matches(teamInvitePassword) || teamInvitePassword != teamInviteConfirmPassword) return
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            try {
                runCatchingApi { authManager.acceptTeamInvite(token = token, password = teamInvitePassword) }
                forgetSignInForms()
                teamInviteSuccess = true
                _loginSuccess.tryEmit(Unit)
            } catch (e: ApiError) {
                errorMessage = e.userMessage(appContext = appContext, context = ErrorContext.INVITE_ACCEPT)
            } finally {
                isLoading = false
            }
        }
    }

    /**
     * A blocked account that proved ownership gets a token to ask for a review
     * (#367): show the review form instead of a dead-end error.
     */
    private fun handleSignInError(e: ApiError, context: ErrorContext) {
        val token = (e as? ApiError.AccountBlocked)?.unlockRequestToken
        if (token != null) {
            errorMessage = null
            verificationNotice = null
            unlockRequestToken = token
        } else {
            errorMessage = e.userMessage(appContext = appContext, context = context)
        }
    }

    private fun resetUnlockRequest() {
        unlockRequestToken = null
        unlockReason = ""
        unlockError = null
        unlockOutcome = null
    }

    fun submitUnlockRequest() {
        val token = unlockRequestToken ?: return
        if (!isUnlockReasonValid || isSubmittingUnlock) return
        viewModelScope.launch {
            isSubmittingUnlock = true
            unlockError = null
            try {
                // JsonObject: this module has no serialization plugin, so a local
                // @Serializable class would have no serializer at runtime.
                apiService.post<kotlinx.serialization.json.JsonObject>(
                    Endpoints.UNLOCK_REQUEST,
                    mapOf("token" to token, "reason" to unlockReason.trim())
                )
                unlockOutcome = UnlockOutcome.SENT
            } catch (e: SolennixException.Auth) {
                unlockOutcome = UnlockOutcome.EXPIRED
            } catch (e: SolennixException.Server) {
                when (e.errorCode) {
                    "already_pending" -> unlockOutcome = UnlockOutcome.ALREADY_PENDING
                    "account_not_blocked" -> unlockOutcome = UnlockOutcome.NOT_BLOCKED
                    "invalid_token" -> unlockOutcome = UnlockOutcome.EXPIRED
                    "invalid_reason" -> unlockError =
                        tr(R.string.auth_unlock_reason_hint, UNLOCK_REASON_MIN, UNLOCK_REASON_MAX)
                    else -> unlockError = tr(R.string.auth_unlock_error)
                }
            } catch (e: SolennixException.RateLimited) {
                unlockError = tr(R.string.auth_error_rate_limited)
            } catch (e: Exception) {
                unlockError = e.toApiError().userMessage(appContext = appContext, context = ErrorContext.LOGIN)
            } finally {
                isSubmittingUnlock = false
            }
        }
    }

    private suspend fun openSession(response: AuthResponse) = runCatchingApi {
        authManager.startSession(response.accessToken, response.refreshToken, response.user)
        forgetSignInForms()
    }

    /** This ViewModel outlives the session: after signing out, the forms show what it holds. */
    private fun forgetSignInForms() {
        loginPassword = ""
        registerPassword = ""
        registerConfirmPassword = ""
        teamInvitePassword = ""
        teamInviteConfirmPassword = ""
        verificationNotice = null
    }

    fun loginWithGoogle(idToken: String, fullName: String?) {
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            resetUnlockRequest()
            try {
                val response: AuthResponse = runCatchingApi {
                    apiService.post<AuthResponse>(
                        Endpoints.GOOGLE_AUTH,
                        mapOf(
                            "id_token" to idToken,
                            "full_name" to fullName,
                            "preferred_language" to appLanguage()
                        )
                    )
                }
                openSession(response)
                _loginSuccess.tryEmit(Unit)
            } catch (e: ApiError) {
                handleSignInError(e, ErrorContext.SOCIAL_LOGIN)
            } finally {
                isLoading = false
            }
        }
    }

    fun loginWithApple(identityToken: String, fullName: String?) {
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            resetUnlockRequest()
            try {
                val response: AuthResponse = runCatchingApi {
                    apiService.post<AuthResponse>(
                        Endpoints.APPLE_AUTH,
                        mapOf(
                            "identity_token" to identityToken,
                            "full_name" to fullName,
                            "preferred_language" to appLanguage()
                        )
                    )
                }
                openSession(response)
                _loginSuccess.tryEmit(Unit)
            } catch (e: ApiError) {
                handleSignInError(e, ErrorContext.SOCIAL_LOGIN)
            } finally {
                isLoading = false
            }
        }
    }
}

/** Final state of an unlock request submission (#367). */
enum class UnlockOutcome { SENT, ALREADY_PENDING, NOT_BLOCKED, EXPIRED }

const val UNLOCK_REASON_MIN = 20
const val UNLOCK_REASON_MAX = 2000

@Serializable
private data class RegisterResponse(
    val user: User,
    val message: String? = null
)

/** Context-specific error messages for auth operations */
private enum class ErrorContext {
    LOGIN,
    REGISTER,
    FORGOT_PASSWORD,
    RESET_PASSWORD,
    INVITE_ACCEPT,
    SOCIAL_LOGIN
}

/** Maps [ApiError] to a user-facing Spanish message depending on the auth operation context. */
private fun ApiError.userMessage(appContext: Context, context: ErrorContext): String = when (this) {
    is ApiError.Unauthorized -> when (context) {
        ErrorContext.LOGIN -> appContext.getString(R.string.auth_error_invalid_credentials)
        ErrorContext.RESET_PASSWORD -> appContext.getString(R.string.auth_error_invalid_or_expired_link)
        ErrorContext.INVITE_ACCEPT -> appContext.getString(R.string.auth_error_invalid_or_expired_link)
        else -> appContext.getString(R.string.auth_error_session_expired)
    }
    is ApiError.Conflict -> when (context) {
        ErrorContext.REGISTER -> appContext.getString(R.string.auth_error_email_taken)
        else -> appContext.getString(R.string.auth_error_conflict)
    }
    is ApiError.Forbidden -> appContext.getString(R.string.auth_error_forbidden)
    is ApiError.PlanLimitExceeded -> appContext.getString(R.string.auth_error_forbidden)
    is ApiError.AccountBlocked -> appContext.getString(R.string.auth_error_account_blocked)
    is ApiError.AccountDeleted -> appContext.getString(R.string.auth_error_account_deleted)
    is ApiError.RateLimited -> appContext.getString(R.string.auth_error_rate_limited)
    is ApiError.NotFound -> appContext.getString(R.string.auth_error_not_found)
    is ApiError.ValidationError -> appContext.getString(R.string.auth_error_validation)
    is ApiError.NetworkError -> appContext.getString(R.string.auth_error_network)
    is ApiError.ServerError -> appContext.getString(R.string.auth_error_server)
    is ApiError.DecodingError -> appContext.getString(R.string.auth_error_decoding)
    is ApiError.SecurityError -> appContext.getString(R.string.auth_error_security)
    is ApiError.Unknown -> appContext.getString(R.string.auth_error_unknown)
}
