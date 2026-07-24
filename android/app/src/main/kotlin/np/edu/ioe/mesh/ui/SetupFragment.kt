package np.edu.ioe.mesh.ui

import android.content.Context
import android.os.Bundle
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.EditText
import android.widget.ProgressBar
import android.widget.TextView
import androidx.fragment.app.Fragment
import kotlinx.coroutines.*
import np.edu.ioe.mesh.R

class SetupFragment : Fragment() {

    private lateinit var nodeUrlField: EditText
    private lateinit var peerNodeField: EditText
    private lateinit var statusLabel: TextView
    private lateinit var progressBar: ProgressBar
    private lateinit var connectButton: Button

    override fun onCreateView(
        inflater: LayoutInflater,
        container: ViewGroup?,
        savedInstanceState: Bundle?
    ): View {
        val view = inflater.inflate(R.layout.fragment_setup, container, false)

        nodeUrlField = view.findViewById(R.id.node_url)
        peerNodeField = view.findViewById(R.id.peer_node)
        statusLabel = view.findViewById(R.id.setup_status)
        progressBar = view.findViewById(R.id.setup_progress)
        connectButton = view.findViewById(R.id.connect_button)

        val prefs = requireContext().getSharedPreferences("mesh", Context.MODE_PRIVATE)
        nodeUrlField.setText(prefs.getString("node_url", MainActivity.DEFAULT_NODE_URL))

        connectButton.setOnClickListener { connect() }
        return view
    }

    private fun connect() {
        val nodeUrl = nodeUrlField.text.toString().trim()
        val peerNodeStr = peerNodeField.text.toString().trim()

        if (peerNodeStr.isEmpty() || peerNodeStr.toIntOrNull()?.let { it < 1 || it > 65534 } != false) {
            statusLabel.text = "Peer node must be 1–65534"
            return
        }

        setProgress(true, "Initializing...")
        val peerNode = peerNodeStr.toInt()
        val profileDir = requireContext().filesDir.absolutePath

        CoroutineScope(Dispatchers.Main).launch {
            try {
                withContext(Dispatchers.Default) {
                    mobile.Mobile.start(profileDir, nodeUrl, peerNode.toLong())
                }
                requireContext().getSharedPreferences("mesh", Context.MODE_PRIVATE)
                    .edit()
                    .putString("node_url", nodeUrl)
                    .putInt("peer_node", peerNode)
                    .apply()
                (activity as? MainActivity)?.openConversationList()
            } catch (e: Exception) {
                setProgress(false, e.message ?: "Startup failed")
            }
        }
    }

    private fun setProgress(inProgress: Boolean, message: String) {
        progressBar.visibility = if (inProgress) View.VISIBLE else View.GONE
        connectButton.isEnabled = !inProgress
        statusLabel.text = message
    }

    companion object {
        fun newInstance(): SetupFragment = SetupFragment()
    }
}
