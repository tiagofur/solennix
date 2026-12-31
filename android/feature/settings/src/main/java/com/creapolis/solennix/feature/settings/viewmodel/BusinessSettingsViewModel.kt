package com.creapolis.solennix.feature.settings.viewmodel

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.feature.settings.R
import com.creapolis.solennix.core.data.util.ImageCompressor
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.put
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import javax.inject.Inject

@Serializable
internal data class BusinessSettingsPayload(
    @SerialName("business_name") val businessName: String,
    @SerialName("show_business_name_in_pdf") val showBusinessNameInPdf: Boolean,
    @SerialName("brand_color") val brandColor: String,
    /** Sent only when the user changes it. */
    @SerialName("document_language") val documentLanguage: String? = null
)

@HiltViewModel
class BusinessSettingsViewModel @Inject constructor(
    @ApplicationContext private val context: Context,
    private val authManager: AuthManager,
    private val apiService: ApiService
) : ViewModel() {

    var businessName by mutableStateOf("")
    var showBusinessNameInPdf by mutableStateOf(false)
    var logoUrl by mutableStateOf<String?>(null)
    var coverUrl by mutableStateOf<String?>(null)
    var brandColor by mutableStateOf("#007AFF")
    var documentLanguage by mutableStateOf("es")
    private var savedDocumentLanguage = "es"

    var isLoading by mutableStateOf(true)
    var isSaving by mutableStateOf(false)
    var isUploadingLogo by mutableStateOf(false)
    var isUploadingCover by mutableStateOf(false)
    var errorMessage by mutableStateOf<String?>(null)
    var saveSuccess by mutableStateOf(false)

    init {
        loadUser()
    }

    fun loadUser() {
        viewModelScope.launch {
            isLoading = true
            errorMessage = null
            try {
                val freshUser: User = apiService.get(Endpoints.ME)
                authManager.storeUser(freshUser)
                populateFromUser(freshUser)
            } catch (e: Exception) {
                // Fallback to cached data if API call fails
                val cachedUser = authManager.currentUser.value
                if (cachedUser != null) {
                    populateFromUser(cachedUser)
                }
                errorMessage = context.getString(R.string.settings_error_load_data, e.message ?: e.javaClass.simpleName)
            } finally {
                isLoading = false
            }
        }
    }

    private fun populateFromUser(user: User) {
        businessName = user.businessName ?: ""
        showBusinessNameInPdf = user.showBusinessNameInPdf ?: true
        logoUrl = user.logoUrl
        coverUrl = user.coverUrl
        brandColor = user.brandColor ?: "#007AFF"
        savedDocumentLanguage = user.documentLanguageCode
        documentLanguage = savedDocumentLanguage
    }

    fun saveBusinessSettings() {
        viewModelScope.launch {
            isSaving = true
            errorMessage = null
            try {
                val payload = BusinessSettingsPayload(
                    businessName = businessName.trim(),
                    showBusinessNameInPdf = showBusinessNameInPdf,
                    brandColor = brandColor,
                    documentLanguage = documentLanguage.takeIf { it != savedDocumentLanguage }
                )
                val updatedUser: User = apiService.put(Endpoints.UPDATE_PROFILE, payload)
                authManager.storeUser(updatedUser)
                savedDocumentLanguage = updatedUser.documentLanguageCode
                saveSuccess = true
            } catch (e: Exception) {
                errorMessage = context.getString(R.string.settings_error_save, e.message ?: e.javaClass.simpleName)
            } finally {
                isSaving = false
            }
        }
    }

    fun uploadLogo(bytes: ByteArray) {
        viewModelScope.launch {
            isUploadingLogo = true
            errorMessage = null
            try {
                // Compress image in a background thread
                val compressedBytes = withContext(Dispatchers.Default) {
                    ImageCompressor.compress(bytes)
                }

                val response = apiService.upload(
                    Endpoints.UPLOAD_IMAGE,
                    compressedBytes,
                    "logo.jpg",
                    "image/jpeg"
                )

                // Update profile with new logo URL
                val payload = mapOf("logo_url" to response.url)
                val updatedUser: User = apiService.put(Endpoints.UPDATE_PROFILE, payload)
                authManager.storeUser(updatedUser)
                logoUrl = response.url
            } catch (e: Exception) {
                errorMessage = context.getString(R.string.settings_business_logo_error, e.message ?: e.javaClass.simpleName)
            } finally {
                isUploadingLogo = false
            }
        }
    }

    fun uploadCover(bytes: ByteArray) {
        viewModelScope.launch {
            isUploadingCover = true
            errorMessage = null
            try {
                // Compress image in a background thread
                val compressedBytes = withContext(Dispatchers.Default) {
                    ImageCompressor.compress(bytes)
                }

                val response = apiService.upload(
                    Endpoints.UPLOAD_IMAGE,
                    compressedBytes,
                    "cover.jpg",
                    "image/jpeg"
                )

                // Update profile with new cover URL
                val payload = mapOf("cover_url" to response.url)
                val updatedUser: User = apiService.put(Endpoints.UPDATE_PROFILE, payload)
                authManager.storeUser(updatedUser)
                coverUrl = response.url
            } catch (e: Exception) {
                errorMessage = context.getString(R.string.settings_business_cover_error, e.message ?: e.javaClass.simpleName)
            } finally {
                isUploadingCover = false
            }
        }
    }
}
